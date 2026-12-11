package com.clickspirit.click_spirit

/**
 * When to ask for POST_NOTIFICATIONS. Android 13 (API 33) and later hide a
 * foreground service's notification until the app holds it, so the screen
 * recording would run with no visible notice. The app asks once, right
 * before the first recording; recording goes ahead whatever the answer.
 */
object NotificationAsk {
    const val PERMISSION = "android.permission.POST_NOTIFICATIONS"
    const val FIRST_SDK = 33

    fun shouldAsk(sdk: Int, granted: Boolean, askedBefore: Boolean): Boolean =
        sdk >= FIRST_SDK && !granted && !askedBefore
}
