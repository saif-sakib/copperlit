import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
}

val localProps = Properties().apply {
    val f = rootProject.file("local.properties")
    if (f.exists()) f.inputStream().use { load(it) }
}

fun configValue(key: String): String {
    val raw = System.getenv(key) ?: localProps.getProperty(key, "")
    return raw.trim().replace("\\", "\\\\").replace("\"", "\\\"")
}

android {
    namespace = "com.copperlit.app"
    compileSdk = 35

    defaultConfig {
        applicationId = "com.copperlit.app"
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "1.0.0"

        buildConfigField("String", "GOOGLE_CLIENT_ID", "\"${configValue("COPPERLIT_GOOGLE_CLIENT_ID")}\"")
        buildConfigField("String", "GOOGLE_CLIENT_SECRET", "\"${configValue("COPPERLIT_GOOGLE_CLIENT_SECRET")}\"")
    }

    val keystorePath = System.getenv("COPPERLIT_KEYSTORE_FILE") ?: localProps.getProperty("COPPERLIT_KEYSTORE_FILE", "")
    signingConfigs {
        if (keystorePath.isNotBlank() && file(keystorePath).exists()) {
            create("release") {
                storeFile = file(keystorePath)
                storePassword = System.getenv("COPPERLIT_KEYSTORE_PASS") ?: localProps.getProperty("COPPERLIT_KEYSTORE_PASS", "")
                keyAlias = System.getenv("COPPERLIT_KEY_ALIAS") ?: localProps.getProperty("COPPERLIT_KEY_ALIAS", "copperlit")
                keyPassword = System.getenv("COPPERLIT_KEY_PASS") ?: localProps.getProperty("COPPERLIT_KEY_PASS", "")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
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
