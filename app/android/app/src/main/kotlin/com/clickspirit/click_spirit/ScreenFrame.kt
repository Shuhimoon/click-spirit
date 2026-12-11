package com.clickspirit.click_spirit

import java.nio.ByteBuffer
import java.nio.ByteOrder

/**
 * The frame format of Mobile.ScreenCapturer: width, height and row stride in
 * bytes (big-endian uint32 each), then stride * height bytes of RGBA pixels.
 * Pure Kotlin, so it runs in JVM unit tests.
 */
object ScreenFrame {
    /** Same as Mobile.FrameHeaderSize in the Go module. */
    const val HEADER_SIZE = 12

    /** Checks the sizes the Go side accepts; returns an error or null. */
    fun check(width: Int, height: Int, stride: Int): String? = when {
        width <= 0 || height <= 0 -> "截圖大小不正確：${width}x$height"
        width > 1 shl 15 || height > 1 shl 15 -> "截圖太大：${width}x$height"
        stride < width * 4 -> "每列位元組數不正確：$stride（寬 $width）"
        else -> null
    }

    /** A buffer with the header written and room for the pixels. */
    fun allocate(width: Int, height: Int, stride: Int): ByteBuffer {
        check(width, height, stride)?.let { throw IllegalArgumentException(it) }
        val buf = ByteBuffer.allocate(HEADER_SIZE + stride * height).order(ByteOrder.BIG_ENDIAN)
        buf.putInt(width)
        buf.putInt(height)
        buf.putInt(stride)
        return buf
    }

    /** Header plus [pixels] (stride * height bytes). */
    fun pack(width: Int, height: Int, stride: Int, pixels: ByteArray): ByteArray {
        require(pixels.size == stride * height) { "像素資料 ${pixels.size} 位元組，應為 ${stride * height}" }
        return allocate(width, height, stride).put(pixels).array()
    }

    /** Reads the header back: (width, height, stride). */
    fun header(frame: ByteArray): Triple<Int, Int, Int> {
        require(frame.size >= HEADER_SIZE) { "截圖資料太短（${frame.size} 位元組）" }
        val buf = ByteBuffer.wrap(frame).order(ByteOrder.BIG_ENDIAN)
        return Triple(buf.int, buf.int, buf.int)
    }
}
