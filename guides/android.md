# Copperlit for Android

[Overview](../README.md) · [All Guides](README.md) · [Desktop Install](install.md) · [Google Drive Sync](google-drive-sync.md)

Copperlit Android is a standalone, offline-first Kotlin app with a local SQLite database, Codeforces problem queue & deadline planner, circular focus timer, floating **Glass Pill** overlay, pure-black **AOD Lock-Screen Mode**, and optional **Google Drive Sync**.

**Requirements:** Android **8.0 (API 26)** or newer.

---

## Option A — Install the Prebuilt APK (Easiest)

1. Download **`copperlit-android.apk`** from [GitHub Releases](https://github.com/Saif-Sakib/copperlit/releases).
   > If no tagged release is published yet, open the latest successful run in [GitHub Actions](https://github.com/Saif-Sakib/copperlit/actions) and download the **`dist-android-apk`** artifact (you will need to be signed into GitHub to download Actions artifacts).
2. Open the `.apk` file in your phone's **Files** app or browser downloads.
3. If Android prompts you, tap **Settings** and allow **Install unknown apps** for that app, then tap **Install**.

---

## Option B — Install from a Computer (USB or Build from Source)

Use this method if you want to install directly from a source checkout over USB.

**Prerequisites:** Java 21, Android SDK Platform 36, and **USB Debugging** enabled on your phone (**Settings → Developer options → USB debugging**).

```sh
git clone https://github.com/Saif-Sakib/copperlit.git
cd copperlit
make install-android
```

- To only build the release APK without installing over USB, run:
  ```sh
  make build-android-release
  ```
  The APK is written to `android/app/build/outputs/apk/release/app-release.apk`.

---

## First-Time Setup (What to Do in the App)

1. **Timer Tab — Focus & Topics**
   - Tap **New Topic** to create study categories (e.g., *Dynamic Programming*, *Graphs*, *System Design*).
   - Pick **Stopwatch** or **Countdown** (`15m`–`60m` or `Custom`), then tap **Start Focus** (or tap directly inside the timer ring to start/pause).
   - Tap **Glass Pill** to float a compact live timer over other apps (drag to move, tap to reopen Copperlit, double-tap to pause/resume).
   - Tap **AOD Mode** for a dim pure-black Always-On / Lock-Screen timer view with anti-burn-in drift.

2. **Queue Tab — Codeforces Tracking**
   - Enter your Codeforces handle and tap **Fetch** (or **Sync CF**) to pull problems, auto-mark Accepted solves, and schedule daily deadlines.
   - Tap any problem card to edit notes, pick a deadline, change status, or open the problem directly in Codeforces.

3. **Today Tab — Goals, Streaks & Charts**
   - Track daily study time, solved problem goals, and streaks.
   - Tap any bar in the **Last 7 Days** chart to inspect that day's Codeforces vs. topic study breakdown.

4. **Settings Tab — Sync, Filters & Backups**
   - Connect **Google Drive Sync** (see [Google Drive Sync Guide](google-drive-sync.md)) to merge seamlessly with Copperlit Desktop.
   - Customize Codeforces contest/rating filters, notification sound, or export/import **JSON** and **CSV** backups anytime.
