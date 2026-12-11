package com.clickspirit.click_spirit

/**
 * Splits a press into short strokes so Stop can end it between strokes.
 *
 * Android rejects a stroke longer than GestureDescription.getMaxGestureDuration()
 * (60 s) with IllegalArgumentException, and before Android 8 (API 26) a stroke
 * cannot be continued. Pure Kotlin so it runs in JVM unit tests.
 */
object HoldPlan {
    /** Same limit as core.MaxHoldMs in Go. */
    const val MAX_HOLD_MS = 60_000L

    /** Longest piece of a split press; Stop waits at most this long. */
    const val CHUNK_MS = 500L

    /** First API level with StrokeDescription.continueStroke. */
    const val CONTINUE_API = 26

    /** Hold length Android will accept: 1..min(systemMaxMs, MAX_HOLD_MS). */
    fun clamp(holdMs: Long, systemMaxMs: Long): Long {
        val limit = if (systemMaxMs > 0) minOf(systemMaxMs, MAX_HOLD_MS) else MAX_HOLD_MS
        return holdMs.coerceIn(1L, limit)
    }

    /** Stroke durations for one press, in order. Never empty. */
    fun chunks(holdMs: Long, systemMaxMs: Long, sdk: Int): List<Long> {
        val total = clamp(holdMs, systemMaxMs)
        if (sdk < CONTINUE_API || total <= CHUNK_MS) return listOf(total)
        val out = ArrayList<Long>()
        var left = total
        while (left > 0) {
            val part = minOf(CHUNK_MS, left)
            out.add(part)
            left -= part
        }
        return out
    }
}
