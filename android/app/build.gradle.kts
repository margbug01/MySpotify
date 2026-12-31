import groovy.json.JsonSlurper
import java.util.Properties

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
    id("org.jetbrains.kotlin.plugin.serialization")
}

// The release key lives outside the repository: keystore.properties (not
// committed) names it, as storeFile, storePassword, keyAlias, keyPassword.
val keystore = Properties().apply {
    rootProject.file("keystore.properties").takeIf { it.exists() }?.inputStream()?.use { load(it) }
}

val desktop = JsonSlurper().parseText(providers.fileContents(rootProject.layout.projectDirectory.file("../mygo.json")).asText.get()) as Map<*, *>
val appVersion = desktop["version"] as String
val (major, minor, patch) = appVersion.split('.').map(String::toInt)

android {
    namespace = "dev.margbug.vinyl"
    compileSdk {
        version = release(37) { minorApiLevel = 2 }
    }
    defaultConfig {
        applicationId = "dev.margbug.vinyl"
        minSdk = 29
        targetSdk = 35
        versionCode = major * 1_000_000 + minor * 1_000 + patch
        versionName = appVersion
        // The Go side (mobile/, built by build.sh) is arm64 only.
        ndk { abiFilters += "arm64-v8a" }
    }
    signingConfigs {
        if (keystore.isNotEmpty()) {
            create("release") {
                storeFile = file(keystore.getProperty("storeFile"))
                storePassword = keystore.getProperty("storePassword")
                keyAlias = keystore.getProperty("keyAlias")
                keyPassword = keystore.getProperty("keyPassword")
            }
        }
    }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
        }
    }
    buildFeatures { compose = true }
}

dependencies {
    // mobile/, bound by gomobile: build.sh writes it.
    implementation(files("libs/vinyl.aar"))
    implementation(platform("androidx.compose:compose-bom:2026.11.01"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("androidx.media3:media3-session:1.11.1")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.13.0")
    implementation("io.coil-kt.coil3:coil-compose:3.6.3")
    implementation("io.coil-kt.coil3:coil-network-core:3.6.3")
    implementation("androidx.palette:palette-ktx:1.0.0")
    testImplementation("junit:junit:4.13.2")
}
