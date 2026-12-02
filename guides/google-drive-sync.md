# Google Drive Sync (Zero Backend)

[Overview](../README.md) · [All Guides](README.md) · [Sync & Backups](sync-and-backup.md) · [Android Setup](android.md) · [Play Store Guide](play-store-release.md)

Copperlit syncs your problems, study topics, sessions, timer state, and portable settings between **Desktop** and the **native Android app** using a single `copperlit-sync.json` file stored inside each user's private Google Drive **App Data folder** (`https://www.googleapis.com/auth/drive.appdata`).

- **Zero developer server**: nothing is ever sent to a Copperlit backend.
- **Private scope**: `drive.appdata` only gives Copperlit access to its own hidden app-data folder, never your personal Drive files or folders.
- **Unified across Play Store Android & Desktop**: Google Play Store Android uses native Google Play Services (`AuthorizationClient`) bound to package `com.copperlit.app` + signing SHA-1 inside the **same Google Cloud project** as Copperlit Desktop's OAuth client. Both automatically share the exact same `appDataFolder` without typing any Client ID on Play Store builds.

---

## 1. Create a Google Cloud Project (One-Time)

1. Open [Google Cloud Console](https://console.cloud.google.com/) and create (or select) a project.
2. Enable **Google Drive API** under **APIs & Services → Library**.
3. Open **Google Auth Platform → Audience / OAuth consent screen**:
   - Choose **External**.
   - Under **Data Access / Scopes**, add `https://www.googleapis.com/auth/drive.appdata` (non-sensitive scope).
   - Add your Privacy Policy URL (`https://saif-sakib.github.io/copperlit/privacy.html`) and publish when distributing via Google Play, or add test users in Testing mode while developing.
4. Under **Clients / Credentials → Create OAuth client ID** in **that same project**:
   - **Desktop app** client ID: used by Copperlit Desktop (`Phone & Cloud → Google Drive`) and optionally by unsigned Android dev builds under **Advanced: Custom OAuth**.
   - **Android** client ID: set package name `com.copperlit.app` and your release/Play App Signing SHA-1 fingerprint so Play Store users get 1-tap native sign-in via Google Play Services.

---

## 2. Connect Copperlit Desktop

1. Open Copperlit Desktop → **Phone & Cloud** (top bar or Settings).
2. Under **Cloud Sync Provider**, select **Google Drive (Recommended)**.
3. Paste your project's **Desktop OAuth Client ID** (and Client Secret if shown in Google Cloud).
4. Click **Sign in with Google Drive**, approve access in your browser, and wait for the initial `copperlit-sync.json` sync to finish.

---

## 3. Connect Copperlit Android

1. Open **Settings → Google Drive Sync**.
2. On registered/Play Store builds, simply tap **Sign in with Google Drive** (1-tap native Google Play authorization — no manual Client ID needed).
3. If testing a local unsigned debug build without a registered SHA-1 Android client, expand **Advanced: Custom OAuth**, paste the **Desktop OAuth Client ID** from the same GCP project, and tap **Sign in with Custom Client ID**.

Both devices now merge deterministically (`SyncMerge`) using idempotent session IDs, tombstones, and timer revision numbers.

---

## 4. Optional: Embed Your Client ID in Custom Builds

Maintainers distributing personal or team builds can bake default credentials in at compile time (never commit real client secrets to git):

- **Desktop (Go ldflags)**:
  ```bash
  go build -tags "desktop,production" \
    -ldflags="-s -w -X github.com/Saif-Sakib/upsolve_tracker/desktop/internal/cloudsync.DefaultGoogleClientID=YOUR_ID -X github.com/Saif-Sakib/upsolve_tracker/desktop/internal/cloudsync.DefaultGoogleClientSecret=YOUR_SECRET" \
    .
  ```
- **Android (Gradle / `android/local.properties` or env vars)**:
  ```properties
  COPPERLIT_GOOGLE_CLIENT_ID=YOUR_ID
  COPPERLIT_GOOGLE_CLIENT_SECRET=YOUR_SECRET
  ```
  Users can still override these in-app from the OAuth settings fields at any time.
