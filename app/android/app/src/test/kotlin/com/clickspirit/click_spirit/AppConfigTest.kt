package com.clickspirit.click_spirit

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * Checks the shipped manifest and accessibility config (L13): the service
 * must not listen to every accessibility event, and the release app must not
 * ask for permissions it never uses. Gradle runs unit tests from the module
 * folder, so the paths are relative to app/android/app.
 */
class AppConfigTest {
    private fun read(path: String): String {
        val f = File(path)
        assertTrue("missing $path (run from app/android/app)", f.exists())
        return f.readText()
    }

    @Test
    fun accessibilityServiceDoesNotListenToEveryEvent() {
        val xml = read("src/main/res/xml/accessibility_service_config.xml")
        assertFalse("typeAllMask wakes the service on every UI change", xml.contains("typeAllMask"))
        assertTrue(xml.contains("canPerformGestures=\"true\""))
        assertTrue(xml.contains("canTakeScreenshot=\"true\""))
        assertFalse("window content is never read", xml.contains("flagReportViewIds"))
    }

    @Test
    fun releaseManifestHasNoInternetPermission() {
        val manifest = read("src/main/AndroidManifest.xml")
        assertFalse(manifest.contains("android.permission.INTERNET"))
        assertTrue(manifest.contains("FOREGROUND_SERVICE_MEDIA_PROJECTION"))
    }

    @Test
    fun manifestDeclaresNotificationPermissionForTheRecordingNotice() {
        val manifest = read("src/main/AndroidManifest.xml")
        assertTrue(
            "Android 13+ hides the recording notification without POST_NOTIFICATIONS",
            manifest.contains("android.permission.POST_NOTIFICATIONS"),
        )
    }
}
