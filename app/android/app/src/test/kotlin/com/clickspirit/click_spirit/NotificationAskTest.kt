package com.clickspirit.click_spirit

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * L18: Android 13 (API 33) and later hide a foreground service's notification
 * until the app holds POST_NOTIFICATIONS. The app asks once before the first
 * screen recording; older Android versions grant it at install.
 */
class NotificationAskTest {
    @Test
    fun asksOnAndroid13AndLaterWhenNotGranted() {
        assertTrue(NotificationAsk.shouldAsk(sdk = 33, granted = false, askedBefore = false))
        assertTrue(NotificationAsk.shouldAsk(sdk = 35, granted = false, askedBefore = false))
    }

    @Test
    fun doesNotAskOnOlderAndroid() {
        assertFalse(NotificationAsk.shouldAsk(sdk = 32, granted = false, askedBefore = false))
        assertFalse(NotificationAsk.shouldAsk(sdk = 26, granted = false, askedBefore = false))
    }

    @Test
    fun doesNotAskTwiceOrWhenGranted() {
        assertFalse(NotificationAsk.shouldAsk(sdk = 34, granted = true, askedBefore = false))
        assertFalse(NotificationAsk.shouldAsk(sdk = 34, granted = false, askedBefore = true))
    }

    @Test
    fun permissionNameMatchesTheManifest() {
        assertTrue(NotificationAsk.PERMISSION == "android.permission.POST_NOTIFICATIONS")
    }
}
