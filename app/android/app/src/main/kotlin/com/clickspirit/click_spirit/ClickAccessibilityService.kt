package com.clickspirit.click_spirit

import android.accessibilityservice.AccessibilityService
import android.accessibilityservice.GestureDescription
import android.annotation.SuppressLint
import android.annotation.TargetApi
import android.graphics.Bitmap
import android.graphics.Path
import android.graphics.PixelFormat
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import android.view.Display
import android.view.Gravity
import android.view.View
import android.view.WindowManager
import android.view.accessibility.AccessibilityEvent
import com.clickspirit.mobile.ClickOverlay
import com.clickspirit.mobile.GestureDispatcher
import com.clickspirit.mobile.Mobile
import com.clickspirit.mobile.ScreenCapturer
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import kotlin.math.max

/**
 * Performs taps for the gomobile [GestureDispatcher] binding, draws the
 * run-time click overlay for [ClickOverlay] and takes screenshots for image
 * steps ([ScreenCapturer], Android 11+ takeScreenshot).
 *
 * gomobile maps Go `int` to Java `long`. [tap] and [showClick] are invoked
 * from the Go runner goroutine. Gesture dispatch and view work run on the
 * main thread, and these methods never wait on the main thread for drawing.
 */
class ClickAccessibilityService : AccessibilityService(), GestureDispatcher, ClickOverlay, ScreenCapturer {
    private val mainHandler = Handler(Looper.getMainLooper())
    private var overlay: ClickOverlayView? = null
    private val removeOverlay = Runnable { detachOverlay() }

    override fun onServiceConnected() {
        super.onServiceConnected()
        instance = this
        try {
            Mobile.setDispatcher(this)
            Mobile.setOverlay(this)
            Mobile.setCapturer(this)
        } catch (t: Throwable) {
            Log.e(TAG, "setDispatcher failed", t)
        }
    }

    override fun onUnbind(intent: android.content.Intent?): Boolean {
        release()
        return super.onUnbind(intent)
    }

    override fun onDestroy() {
        release()
        super.onDestroy()
    }

    private fun release() {
        if (instance === this) {
            instance = null
            try {
                // Without the service there is nobody to tap or take screenshots.
                Mobile.stop()
                Mobile.setDispatcher(null)
                Mobile.setOverlay(null)
                Mobile.setCapturer(null)
            } catch (t: Throwable) {
                Log.w(TAG, "release: clearing Go bindings failed", t)
            }
        }
        mainHandler.post {
            detachOverlay()
            bubble?.hide()
            bubble = null
            tapRecorder?.detach()
            tapRecorder = null
        }
    }

    override fun onAccessibilityEvent(event: AccessibilityEvent?) {
        // Only announcements are subscribed (see accessibility_service_config.xml).
        Log.d(TAG, "accessibility event ignored: ${event?.eventType}")
    }

    override fun onInterrupt() {}

    override fun showClick(x: Long, y: Long, label: String?) {
        val text = label ?: ""
        mainHandler.post {
            val view = attachOverlay() ?: return@post
            mainHandler.removeCallbacks(removeOverlay)
            view.addRipple(x.toFloat(), y.toFloat(), text)
        }
    }

    override fun showCountdown(seconds: Long) {
        mainHandler.post {
            if (seconds <= 0) {
                overlay?.setCountdown(0)
                return@post
            }
            val view = attachOverlay() ?: return@post
            mainHandler.removeCallbacks(removeOverlay)
            view.setCountdown(seconds.toInt())
        }
    }

    private var bubble: BubbleOverlay? = null
    private var tapRecorder: TapRecorderOverlay? = null

    /** 小浮窗 on/off. Safe from any thread. */
    fun setBubbleVisible(on: Boolean) {
        mainHandler.post {
            if (on) {
                val b = bubble ?: BubbleOverlay(
                    this,
                    onAction = { action -> onBubbleAction(action) },
                    onRect = { x, y, w, h, visible ->
                        try {
                            Mobile.setBubbleRect(x.toLong(), y.toLong(), w.toLong(), h.toLong(), visible)
                        } catch (t: Throwable) {
                            Log.w(TAG, "bubble: setBubbleRect failed", t)
                        }
                    },
                ).also { bubble = it }
                b.recording = tapRecorder != null
                b.show()
            } else {
                bubble?.hide()
            }
        }
    }

    private fun onBubbleAction(action: String) {
        val listener = bubbleListener
        if (listener != null) {
            listener(action)
        } else if (action == "stop") {
            // The app is gone; stopping still works without it.
            Thread { Mobile.stop() }.start()
        }
    }

    /** Colours the bubble blue while a script runs. */
    fun setBubbleRunning(running: Boolean) {
        mainHandler.post { bubble?.running = running }
    }

    val isTapRecording: Boolean
        get() = tapRecorder != null

    /**
     * Starts the tap-through recorder overlay (see [TapRecorderOverlay]).
     * Taps are timed from [startUptime] (SystemClock.uptimeMillis). Main thread.
     */
    fun startTapRecording(startUptime: Long): Boolean {
        if (tapRecorder != null) return true
        val rec = TapRecorderOverlay(this, startUptime)
        if (!rec.attach()) return false
        tapRecorder = rec
        // Keep the bubble above the recorder so its presses are not recorded.
        bubble?.let {
            it.recording = true
            it.raise()
        }
        return true
    }

    /** Stops the recorder and returns the taps as JSON, or null. Main thread. */
    fun stopTapRecording(): String? {
        val rec = tapRecorder ?: return null
        tapRecorder = null
        rec.detach()
        bubble?.recording = false
        return rec.tapsJson()
    }

    private var picker: ScreenPickOverlay? = null

    /**
     * 螢幕點選座標 / 從螢幕擷取設定圓形 on Android: adds a full-screen,
     * touchable TYPE_ACCESSIBILITY_OVERLAY that reports the tap (or the
     * dragged circle) in raw screen pixels, the same space dispatchGesture
     * uses, then removes itself. [done] runs on the main thread once.
     */
    fun startPick(mode: String, done: (Map<String, Any?>) -> Unit) {
        mainHandler.post {
            picker?.let { finishPick(it) }
            val wm = getSystemService(WINDOW_SERVICE) as? WindowManager
            if (wm == null) {
                done(mapOf("ok" to false, "error" to "無法取得 WindowManager"))
                return@post
            }
            lateinit var view: ScreenPickOverlay
            view = ScreenPickOverlay(this, mode == "circle") { result ->
                finishPick(view)
                done(result)
            }
            val params = WindowManager.LayoutParams(
                WindowManager.LayoutParams.MATCH_PARENT,
                WindowManager.LayoutParams.MATCH_PARENT,
                WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
                WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN or
                    WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS,
                PixelFormat.TRANSLUCENT,
            ).apply {
                gravity = Gravity.TOP or Gravity.START
                title = "click-spirit-picker"
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                    layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
                }
            }
            try {
                wm.addView(view, params)
                picker = view
                view.requestFocus()
            } catch (t: Throwable) {
                Log.e(TAG, "cannot add pick overlay", t)
                done(mapOf("ok" to false, "error" to "無法顯示選取浮層：${t.message}"))
            }
        }
    }

    private fun finishPick(view: ScreenPickOverlay) {
        if (picker === view) picker = null
        try {
            (getSystemService(WINDOW_SERVICE) as? WindowManager)?.removeView(view)
        } catch (t: Throwable) {
            Log.w(TAG, "pick: remove overlay failed", t)
        }
    }

    /** Adds the click-through overlay window on first use. Main thread only. */
    private fun attachOverlay(): ClickOverlayView? {
        overlay?.let { return it }
        val wm = getSystemService(WINDOW_SERVICE) as? WindowManager ?: return null
        val view = ClickOverlayView(this) {
            // Keep the window briefly between clicks, then remove it.
            mainHandler.removeCallbacks(removeOverlay)
            mainHandler.postDelayed(removeOverlay, IDLE_REMOVE_MS)
        }
        val params = WindowManager.LayoutParams(
            WindowManager.LayoutParams.MATCH_PARENT,
            WindowManager.LayoutParams.MATCH_PARENT,
            WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
            WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or
                WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
                WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN or
                WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS,
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.TOP or Gravity.START
            title = "click-spirit-overlay"
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
            }
        }
        return try {
            wm.addView(view, params)
            overlay = view
            view
        } catch (t: Throwable) {
            Log.e(TAG, "cannot add click overlay", t)
            null
        }
    }

    private fun detachOverlay() {
        val view = overlay ?: return
        overlay = null
        try {
            (getSystemService(WINDOW_SERVICE) as? WindowManager)?.removeView(view)
        } catch (t: Throwable) {
            Log.w(TAG, "remove overlay", t)
        }
    }

    /** Bumped by [cancel]; a press started under an older value stops. */
    private val cancelGen = AtomicLong(0)

    override fun cancel() {
        val gen = cancelGen.incrementAndGet()
        Log.i(TAG, "cancel: ending the current press (gen $gen)")
    }

    override fun screenWidth(): Long = screenSize()?.first?.toLong() ?: 0L

    override fun screenHeight(): Long = screenSize()?.second?.toLong() ?: 0L

    /** Real screen size in the raw pixels dispatchGesture uses, or null. */
    private fun screenSize(): Pair<Int, Int>? = try {
        val wm = getSystemService(WINDOW_SERVICE) as? WindowManager
        when {
            wm == null -> null
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.R -> {
                val b = wm.maximumWindowMetrics.bounds
                Pair(b.width(), b.height())
            }
            else -> {
                val m = android.util.DisplayMetrics()
                @Suppress("DEPRECATION")
                wm.defaultDisplay.getRealMetrics(m)
                Pair(m.widthPixels, m.heightPixels)
            }
        }
    } catch (t: Throwable) {
        Log.w(TAG, "screen size unavailable", t)
        null
    }

    override fun tap(x: Long, y: Long, durationMs: Long, count: Long): Boolean {
        if (Looper.myLooper() == Looper.getMainLooper()) {
            Log.e(TAG, "Tap called on the main thread; refusing to block")
            return false
        }
        val gen = cancelGen.get()
        val n = if (count < 1) 1 else count
        val systemMax = GestureDescription.getMaxGestureDuration()
        val parts = HoldPlan.chunks(durationMs, systemMax, Build.VERSION.SDK_INT)
        if (durationMs > parts.sum()) {
            Log.w(TAG, "tap: hold $durationMs ms is longer than Android allows; using ${parts.sum()} ms")
        }
        Log.d(TAG, "tap: ($x,$y) hold=${parts.sum()} ms in ${parts.size} part(s) x$n")
        var i = 0L
        while (i < n) {
            if (cancelGen.get() != gen) {
                Log.i(TAG, "tap: cancelled before press ${i + 1}/$n")
                return false
            }
            if (!press(x.toFloat(), y.toFloat(), parts, gen)) return false
            i++
        }
        return true
    }

    /**
     * One press made of [parts] continued strokes. False if it failed or was
     * cancelled. HoldPlan returns more than one part only on API 26+, where
     * willContinue and continueStroke exist.
     */
    @SuppressLint("NewApi")
    private fun press(x: Float, y: Float, parts: List<Long>, gen: Long): Boolean {
        val path = Path().apply { moveTo(x, y) }
        var prev: GestureDescription.StrokeDescription? = null
        for ((index, part) in parts.withIndex()) {
            val last = index == parts.size - 1
            if (cancelGen.get() != gen) {
                // Lift the finger where it is instead of leaving it down.
                if (prev != null && Build.VERSION.SDK_INT >= HoldPlan.CONTINUE_API) {
                    send(prev.continueStroke(path, 0, 1, false), 1)
                }
                Log.i(TAG, "press: cancelled after ${index} of ${parts.size} part(s)")
                return false
            }
            val stroke = try {
                when {
                    parts.size == 1 -> GestureDescription.StrokeDescription(path, 0, part)
                    prev == null -> GestureDescription.StrokeDescription(path, 0, part, true)
                    else -> prev.continueStroke(path, 0, part, !last)
                }
            } catch (e: IllegalArgumentException) {
                Log.e(TAG, "press: Android refused a $part ms stroke", e)
                return false
            }
            if (!send(stroke, part)) {
                Log.w(TAG, "press: part ${index + 1}/${parts.size} was not completed")
                return false
            }
            prev = stroke
        }
        return true
    }

    /** Dispatches one stroke on the main thread and waits for it. */
    private fun send(stroke: GestureDescription.StrokeDescription, durationMs: Long): Boolean {
        val latch = CountDownLatch(1)
        val ok = AtomicBoolean(false)
        mainHandler.post {
            try {
                val gesture = GestureDescription.Builder().addStroke(stroke).build()
                val dispatched = dispatchGesture(
                    gesture,
                    object : GestureResultCallback() {
                        override fun onCompleted(gestureDescription: GestureDescription?) {
                            ok.set(true)
                            latch.countDown()
                        }

                        override fun onCancelled(gestureDescription: GestureDescription?) {
                            Log.d(TAG, "send: gesture cancelled by the system")
                            latch.countDown()
                        }
                    },
                    null,
                )
                if (!dispatched) {
                    Log.w(TAG, "send: dispatchGesture returned false")
                    latch.countDown()
                }
            } catch (t: Throwable) {
                // Never let a bad gesture crash the app on the main thread.
                Log.e(TAG, "send: dispatchGesture threw", t)
                latch.countDown()
            }
        }
        if (!latch.await(durationMs + 3000L, TimeUnit.MILLISECONDS)) {
            Log.w(TAG, "send: no result after ${durationMs + 3000L} ms")
            return false
        }
        return ok.get()
    }

    private var lastShotAt = 0L

    /**
     * Takes one screenshot of the default display (Android 11+) and calls
     * [done] on the main thread with a software ARGB_8888 bitmap or an
     * error message. Our own click overlay and bubble are hidden for the
     * shot so they never end up in a template match. Main thread or any
     * thread.
     */
    fun captureBitmap(done: (Bitmap?, String?) -> Unit) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) {
            Log.w(TAG, "captureBitmap: API ${Build.VERSION.SDK_INT} has no takeScreenshot")
            mainHandler.post { done(null, "截圖需要 Android 11 以上") }
            return
        }
        mainHandler.post {
            // The system refuses screenshots closer than ~333 ms apart.
            val wait = max(0L, lastShotAt + SHOT_INTERVAL_MS - SystemClock.uptimeMillis())
            val hidden = hideOwnWindows()
            // Give the window manager a frame to apply the hidden views.
            val delay = max(wait, if (hidden.isEmpty()) 0L else 60L)
            Log.d(TAG, "captureBitmap: hid ${hidden.size} own windows, shooting in $delay ms")
            mainHandler.postDelayed({
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) shoot(hidden, done)
            }, delay)
        }
    }

    private fun hideOwnWindows(): List<View> {
        val views = mutableListOf<View>()
        overlay?.let { if (it.visibility == View.VISIBLE) views.add(it) }
        bubble?.let { if (it.attached && it.visibility == View.VISIBLE) views.add(it) }
        views.forEach { it.visibility = View.INVISIBLE }
        return views
    }

    @TargetApi(Build.VERSION_CODES.R)
    private fun shoot(hidden: List<View>, done: (Bitmap?, String?) -> Unit) {
        lastShotAt = SystemClock.uptimeMillis()
        val restore = { hidden.forEach { it.visibility = View.VISIBLE } }
        try {
            takeScreenshot(
                Display.DEFAULT_DISPLAY,
                mainExecutor,
                object : TakeScreenshotCallback {
                    override fun onSuccess(screenshot: ScreenshotResult) {
                        restore()
                        val buffer = screenshot.hardwareBuffer
                        val bitmap = try {
                            val hw = Bitmap.wrapHardwareBuffer(buffer, screenshot.colorSpace)
                            val soft = hw?.copy(Bitmap.Config.ARGB_8888, false)
                            hw?.recycle()
                            soft
                        } catch (t: Throwable) {
                            Log.e(TAG, "screenshot copy failed", t)
                            null
                        } finally {
                            buffer.close()
                        }
                        if (bitmap == null) {
                            Log.w(TAG, "takeScreenshot: could not copy the hardware buffer")
                            done(null, "無法讀取截圖")
                        } else {
                            Log.i(TAG, "takeScreenshot: ${bitmap.width}x${bitmap.height}")
                            done(bitmap, null)
                        }
                    }

                    override fun onFailure(errorCode: Int) {
                        restore()
                        Log.w(TAG, "takeScreenshot failed with code $errorCode")
                        done(null, screenshotError(errorCode))
                    }
                },
            )
        } catch (t: Throwable) {
            restore()
            Log.e(TAG, "takeScreenshot failed", t)
            done(null, "截圖失敗：${t.message ?: t}")
        }
    }

    /**
     * [ScreenCapturer] for the Go runner (image steps). Called on a Go
     * goroutine; blocks until the screenshot is ready.
     */
    override fun captureRGBA(): ByteArray {
        if (Looper.myLooper() == Looper.getMainLooper()) {
            throw IllegalStateException("captureRGBA called on the main thread")
        }
        Log.d(TAG, "captureRGBA: screenshot for an image step")
        val latch = CountDownLatch(1)
        val shot = AtomicReference<Bitmap?>(null)
        val error = AtomicReference<String?>(null)
        captureBitmap { bitmap, err ->
            shot.set(bitmap)
            error.set(err)
            latch.countDown()
        }
        if (!latch.await(CAPTURE_TIMEOUT_MS, TimeUnit.MILLISECONDS)) {
            Log.e(TAG, "captureRGBA: no screenshot after $CAPTURE_TIMEOUT_MS ms")
            throw Exception("截圖逾時")
        }
        val bitmap = shot.get() ?: run {
            Log.w(TAG, "captureRGBA failed: ${error.get()}")
            throw Exception(error.get() ?: "截圖失敗")
        }
        try {
            val frame = frameBytes(bitmap)
            Log.d(TAG, "captureRGBA: ${frame.size} bytes")
            return frame
        } finally {
            bitmap.recycle()
        }
    }

    companion object {
        private const val TAG = "ClickSpiritA11y"
        private const val IDLE_REMOVE_MS = 3000L
        private const val SHOT_INTERVAL_MS = 350L
        private const val CAPTURE_TIMEOUT_MS = 5000L

        /**
         * Frame for Mobile.ScreenCapturer: width, height, row stride (big-endian
         * uint32 each), then the RGBA pixels of an ARGB_8888 bitmap.
         */
        fun frameBytes(bitmap: Bitmap): ByteArray {
            check(Mobile.FrameHeaderSize.toInt() == ScreenFrame.HEADER_SIZE) { "frame header size differs from Go" }
            val buf = ScreenFrame.allocate(bitmap.width, bitmap.height, bitmap.rowBytes)
            bitmap.copyPixelsToBuffer(buf)
            return buf.array()
        }

        /** Chinese message for a takeScreenshot error code. */
        fun screenshotError(code: Int): String = when (code) {
            AccessibilityService.ERROR_TAKE_SCREENSHOT_NO_ACCESSIBILITY_ACCESS ->
                "無障礙服務沒有截圖權限：請到系統設定把點擊精靈的無障礙服務關掉再打開"
            AccessibilityService.ERROR_TAKE_SCREENSHOT_INTERVAL_TIME_SHORT -> "截圖太頻繁，請稍後再試"
            AccessibilityService.ERROR_TAKE_SCREENSHOT_SECURE_WINDOW -> "畫面上有受保護的視窗，系統不允許截圖"
            else -> "截圖失敗（錯誤碼 $code）"
        }

        @Volatile
        var instance: ClickAccessibilityService? = null
            private set

        /** Set by MainActivity: bubble button presses go to Flutter. */
        @Volatile
        var bubbleListener: ((String) -> Unit)? = null
    }
}
