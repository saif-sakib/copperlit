# Google Drive Sync (Zero Backend)

[Project overview](../README.md) · [Phone & data guide](phone-and-data.md)

Copperlit syncs your problems, study topics, sessions, timer state, and portable settings between **Desktop** and the **native Android app** using a single `copperlit-sync.json` file stored inside each user's private Google Drive **App Data folder** (`https://www.googleapis.com/auth/drive.appdata`).

- **Zero developer server**: nothing is ever sent to a Copperlit backend.
- **Private scope**: `drive.appdata` only gives Copperlit access to its own hidden app-data folder, never your personal Drive files or folders.
- **Same OAuth Client across devices**: Desktop and Android share the same Google Cloud **Desktop app** OAuth Client ID via PKCE loopback sign-in (`http://127.0.0.1:<port>/callback`).

---

## 1. Create a Free Google Cloud OAuth Client (One-Time)

If your Copperlit build does not already embed an OAuth Client ID, create a free one in your own Google Cloud project:

1. Open [Google Cloud Console](https://console.cloud.google.com/) and create (or select) a project.
2. Enable **Google Drive API** under **APIs & Services → Library**.
3. Open **Google Auth Platform → Audience** (or **OAuth consent screen**):
   - Choose **External**.
   - While in **Testing** mode, add your Gmail address (and any friends you share your build with) under **Test users**.
   - Under **Data Access / Scopes**, add `https://www.googleapis.com/auth/drive.appdata`.
4. Open **Clients / Credentials → Create OAuth client ID**:
   - Application type: **Desktop app** (this works for both Copperlit Desktop and Copperlit Android PKCE loopback).
   - Copy the **Client ID** (and optional **Client Secret** — PKCE does not require sharing a secret with end users unless Google Cloud prompts you during Desktop exchange).

> Google verification is only needed if you want to publish the OAuth Client ID publicly to strangers outside Testing mode. For personal use or small groups, Testing mode (up to 100 test users) works immediately for free.

---

## 2. Connect Copperlit Desktop

1. Open Copperlit Desktop → **Phone & Cloud** (top bar or Settings).
2. Under **Cloud Sync Provider**, select **Google Drive (Recommended)**.
3. Paste your **Google OAuth Client ID** (and Client Secret if shown in Google Cloud).
4. Click **Sign in with Google Drive**, approve access in your browser, and wait for the initial `copperlit-sync.json` sync to finish.

---

## 3. Connect Copperlit Android

1. Install and launch **Copperlit Android** (`make install-android`).
2. Open the **Sync** tab.
3. Under **Google Drive Sync**, expand **OAuth Client Settings** if hidden and paste the **exact same Client ID** used on Desktop.
4. Tap **Sign in with Google Drive**, pick the same Google account in Chrome Custom Tabs, and return to Copperlit.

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
