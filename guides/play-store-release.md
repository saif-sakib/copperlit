# Google Play Store Publishing Guide (Copperlit Android)

[Overview](../README.md) · [All Guides](README.md) · [Android Setup](android.md) · [Google Drive Sync](google-drive-sync.md)

Copperlit Android includes a local SQLite database, Codeforces tracking, a focus timer, and optional Google Drive sync. Install Android SDK Platform 36 and Java 21 for the build. [Google Play target API requirements](https://support.google.com/googleplay/android-developer/answer/11926878)

---

## 1. Create a Release Upload Keystore (One-Time)

Keep your keystore safe and **never commit it to git** (`*.jks` and `*.keystore` are gitignored):

```bash
keytool -genkeypair -v \
  -keystore ~/copperlit-release.jks \
  -keyalg RSA -keysize 2048 -validity 10000 \
  -alias copperlit
```

Add these local signing properties to `android/local.properties` (also gitignored):

```properties
COPPERLIT_KEYSTORE_FILE=/home/youruser/copperlit-release.jks
COPPERLIT_KEYSTORE_PASS=your-store-password
COPPERLIT_KEY_ALIAS=copperlit
COPPERLIT_KEY_PASS=your-key-password
```

---

## 2. Register Both Android & Desktop Clients in One Google Cloud Project

To ensure Google Play users can 1-tap sign in AND automatically share the exact same `appDataFolder/copperlit-sync.json` file with Copperlit Desktop:

1. Open your existing [Google Cloud Console](https://console.cloud.google.com/) project (the **same** project containing your Desktop OAuth Client ID).
2. Under **APIs & Services → Credentials → Create OAuth client ID**, create an **Android** client ID:
   - Package name: `com.copperlit.app`
   - SHA-1 signing certificate fingerprint:
     - First add your **upload key / local release SHA-1**:
       ```bash
       keytool -list -v -keystore ~/copperlit-release.jks -alias copperlit | grep SHA1
       ```
     - After uploading your first internal test build in Play Console, copy the **App signing key certificate (SHA-1)** from **Play Console → Setup / Test and release → App integrity → App signing** and create a second Android OAuth client ID in the same GCP project for `com.copperlit.app` with Play's SHA-1 (no code changes or secrets in the APK needed!).
3. Ensure **Google Auth Platform → Audience / OAuth consent screen**:
   - Scope includes `https://www.googleapis.com/auth/drive.appdata` (non-sensitive scope).
   - Fill out Privacy Policy URL: `https://saif-sakib.github.io/copperlit/privacy.html`.
   - Click **Publish App** when ready to leave Testing mode.

---

## 3. Build the Signed Android App Bundle (`.aab`)

Set `COPPERLIT_ANDROID_VERSION_CODE` to an integer higher than the last uploaded build and `COPPERLIT_ANDROID_VERSION_NAME` to the displayed version. Both accept environment variables or `android/local.properties`. The defaults are `1` and `1.0.0`.

```bash
make bundle-android-release
```

This target requires your upload keystore. It writes `android/app/build/outputs/bundle/release/app-release.aab`. [Play App Signing](https://developer.android.com/studio/publish/app-signing)

Use the local APK for USB testing. It uses the Android debug key when no release key is configured.

```bash
make install-android
```

---

## 4. Play Console Declarations Checklist

1. **Privacy Policy URL**: `https://saif-sakib.github.io/copperlit/privacy.html` (served from `docs/privacy.html` when GitHub Pages is enabled).
2. **Data Safety**:
   - Copperlit collects no analytics/telemetry to developer servers.
   - Codeforces handle & study sync data stay on-device or in the user's own Google Drive (`drive.appdata`, optional & user-initiated).
3. **App Content → Foreground Service Permissions (`specialUse`)**:
   - Declare `specialUse` for the user-initiated study stopwatch and countdown timer (`TimerService`).
   - Record the user starting the timer, opening another app with the Glass Pill visible, and pausing or ending the timer. Include the countdown alert. [Foreground service declarations](https://support.google.com/googleplay/android-developer/answer/13392821)
4. **Optional Floating Glass Pill Overlay (`SYSTEM_ALERT_WINDOW`)**:
   - Disabled by default and only requested when the user explicitly toggles **Glass Pill** on. Disclosed in `docs/privacy.html` as a user-initiated productivity timer overlay with zero screen capture or data transmission.
