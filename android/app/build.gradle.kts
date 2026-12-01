import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
}

val localProps = Properties().apply {
    val f = rootProject.file("local.properties")
    if (f.exists()) f.inputStream().use { load(it) }
}

fun localValue(key: String): String = System.getenv(key) ?: localProps.getProperty(key, "")

fun configValue(key: String): String = localValue(key).trim().replace("\\", "\\\\").replace("\"", "\\\"")

val signingMode = providers.gradleProperty("copperlitSigning").orNull
val keystorePath = localValue("COPPERLIT_KEYSTORE_FILE")
require(signingMode != "upload" || keystorePath.isNotBlank()) {
    "Set COPPERLIT_KEYSTORE_FILE and the upload key credentials to build a Play release bundle."
}

android {
    namespace = "com.copperlit.app"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.copperlit.app"
        minSdk = 26
        targetSdk = 36
        versionCode = localValue("COPPERLIT_ANDROID_VERSION_CODE").trim().ifEmpty { "1" }.toInt()
        versionName = localValue("COPPERLIT_ANDROID_VERSION_NAME").trim().ifEmpty { "1.0.0" }

        buildConfigField("String", "GOOGLE_CLIENT_ID", "\"${configValue("COPPERLIT_GOOGLE_CLIENT_ID")}\"")
        buildConfigField("String", "GOOGLE_CLIENT_SECRET", "\"${configValue("COPPERLIT_GOOGLE_CLIENT_SECRET")}\"")
    }

    signingConfigs {
        if (keystorePath.isNotBlank()) {
            val keystore = file(keystorePath)
            require(keystore.isFile) { "COPPERLIT_KEYSTORE_FILE must point to the upload keystore." }
            create("release") {
                storeFile = keystore
                storePassword = localValue("COPPERLIT_KEYSTORE_PASS")
                keyAlias = localValue("COPPERLIT_KEY_ALIAS").ifEmpty { "copperlit" }
                keyPassword = localValue("COPPERLIT_KEY_PASS")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
                ?: signingConfigs.findByName("debug").takeIf { signingMode == "local" }
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        buildConfig = true
        aidl = false
        shaders = false
    }

    packaging {
        resources {
            excludes += "/META-INF/{AL2.0,LGPL2.1}"
        }
    }
}

dependencies {
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.appcompat)
    implementation(libs.androidx.activity.ktx)
    implementation(libs.androidx.recyclerview)
    implementation(libs.androidx.browser)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.play.services.auth)

    testImplementation(libs.junit)
    testImplementation(libs.org.json)
}
