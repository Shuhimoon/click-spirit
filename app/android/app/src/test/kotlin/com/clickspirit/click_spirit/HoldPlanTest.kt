package com.clickspirit.click_spirit

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class HoldPlanTest {
    @Test
    fun shortTapIsOneStroke() {
        assertEquals(listOf(1L), HoldPlan.chunks(0, 60_000, 26))
        assertEquals(listOf(1L), HoldPlan.chunks(-5, 60_000, 26))
        assertEquals(listOf(120L), HoldPlan.chunks(120, 60_000, 26))
    }

    @Test
    fun longHoldIsSplitSoStopIsQuick() {
        val parts = HoldPlan.chunks(1_300, 60_000, 26)
        assertEquals(listOf(500L, 500L, 300L), parts)
        assertEquals(1_300L, parts.sum())
    }

    @Test
    fun oldAndroidCannotContinueStrokes() {
        // Before Android 8 a stroke cannot be continued: one stroke, clamped.
        assertEquals(listOf(2_000L), HoldPlan.chunks(2_000, 60_000, 24))
        assertEquals(listOf(60_000L), HoldPlan.chunks(90_000, 60_000, 24))
    }

    @Test
    fun holdIsClampedToTheSystemLimit() {
        val parts = HoldPlan.chunks(120_000, 60_000, 26)
        assertEquals(60_000L, parts.sum())
        assertTrue(parts.all { it in 1..HoldPlan.CHUNK_MS })
    }

    @Test
    fun unknownSystemLimitFallsBackToSixtySeconds() {
        assertEquals(60_000L, HoldPlan.chunks(70_000, 0, 26).sum())
    }

    @Test
    fun clampMatchesGoLimit() {
        assertEquals(60_000L, HoldPlan.MAX_HOLD_MS)
        assertEquals(60_000L, HoldPlan.clamp(999_999, 0))
        assertEquals(10_000L, HoldPlan.clamp(999_999, 10_000))
        assertEquals(1L, HoldPlan.clamp(0, 10_000))
    }
}
