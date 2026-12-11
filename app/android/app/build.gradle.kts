import java.io.FileInputStream
import java.util.Properties

plugins {
    id("com.android.application")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

// Release signing. Your own key comes from, in order:
//  1. environment variables CLICK_SPIRIT_KEYSTORE_PATH, CLICK_SPIRIT_KEYSTORE_PASSWORD,
//     CLICK_SPIRIT_KEY_ALIAS and CLICK_SPIRIT_KEY_PASSWORD (CI sets these from secrets
//     with scripts/android-release-signing.sh), or
//  2. android/key.properties with storeFile, storePassword, keyAlias, keyPassword.
// With neither, the release APK is signed with the debug key and the build says so.
val keyProps = Properties().apply {
    val f = rootProject.file("key.properties")
    if (f.exists()) FileInputStream(f).use { load(it) }
}

fun signingValue(env: String, prop: String): String? =
    System.getenv(env)?.takeIf { it.isNotBlank() } ?: keyProps.getProperty(prop)?.takeIf { it.isNotBlank() }

val releaseStore = signingValue("CLICK_SPIRIT_KEYSTORE_PATH", "storeFile")
val releaseStorePassword = signingValue("CLICK_SPIRIT_KEYSTORE_PASSWORD", "storePassword")
val releaseKeyAlias = signingValue("CLICK_SPIRIT_KEY_ALIAS", "keyAlias")
val releaseKeyPassword = signingValue("CLICK_SPIRIT_KEY_PASSWORD", "keyPassword")
val hasReleaseKey = releaseStore != null
if (hasReleaseKey) {
    val missing = listOfNotNull(
        "store password".takeIf { releaseStorePassword == null },
        "key alias".takeIf { releaseKeyAlias == null },
        "key password".takeIf { releaseKeyPassword == null },
    )
    if (missing.isNotEmpty()) {
        throw GradleException("Release keystore is set but missing: ${missing.joinToString()}")
    }
    if (!file(releaseStore!!).exists()) {
        throw GradleException("Release keystore not found: $releaseStore")
    }
    logger.lifecycle("click-spirit: release APK will be signed with your keystore")
} else {
    logger.warn("click-spirit: no release keystore; the release APK is signed with the DEBUG key (see README)")
}

android {
    namespace = "com.clickspirit.click_spirit"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    defaultConfig {
        // TODO: Specify your own unique Application ID (https://developer.android.com/studio/build/application-id.html).
        applicationId = "com.clickspirit.click_spirit"
        // You can update the following values to match your application needs.
        // For more information, see: https://flutter.dev/to/review-gradle-config.
        minSdk = 24
        targetSdk = flutter.targetSdkVersion
        // Uses the version code from pubspec.yaml. When using split APKs, 1000 * ABI_VERSION
        // is added automatically by Flutter. (https://developer.android.com/studio/build/configure-apk-splits#configure-APK-versions)
        // You can force using the value of versionCode by specifying the `-P force-version-code-ignoring-abi=true`
        // flag during build.
        versionCode = flutter.versionCode
        versionName = flutter.versionName
    }

    testOptions {
        // Plain JVM unit tests: android.util.Log and friends return defaults.
        unitTests.isReturnDefaultValues = true
    }

    signingConfigs {
        if (hasReleaseKey) {
            create("release") {
                storeFile = file(releaseStore!!)
                storePassword = releaseStorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
    }

    buildTypes {
        release {
            signingConfig = if (hasReleaseKey) {
                signingConfigs.getByName("release")
            } else {
                signingConfigs.getByName("debug")
            }
        }
    }
}

kotlin {
    compilerOptions {
        jvmTarget = org.jetbrains.kotlin.gradle.dsl.JvmTarget.JVM_17
    }
}

flutter {
    source = "../.."
}

dependencies {
    implementation(fileTree(mapOf("dir" to "libs", "include" to listOf("*.aar"))))
    testImplementation("junit:junit:4.13.2")
}
