package com.clickspirit.click_spirit

import android.accessibilityservice.AccessibilityService
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ScreenshotErrorTest {
    @Test
    fun knownCodesHaveChineseMessages() {
        assertTrue(
            ClickAccessibilityService.screenshotError(AccessibilityService.ERROR_TAKE_SCREENSHOT_NO_ACCESSIBILITY_ACCESS)
                .contains("關掉再打開"),
        )
        assertEquals(
            "截圖太頻繁，請稍後再試",
            ClickAccessibilityService.screenshotError(AccessibilityService.ERROR_TAKE_SCREENSHOT_INTERVAL_TIME_SHORT),
        )
    }

    @Test
    fun unknownCodesShowTheCode() {
        assertEquals("截圖失敗（錯誤碼 999）", ClickAccessibilityService.screenshotError(999))
    }
}
