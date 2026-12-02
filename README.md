<p align="center">
  <img src="desktop/build/appicon.svg" width="64" alt="Copperlit icon" />
</p>

<h1 align="center">Copperlit</h1>

<p align="center">
  An offline-first daily planner, study tracker, Codeforces upsolve queue, and focus timer for <strong>Desktop</strong>, <strong>Android</strong>, and <strong>Web</strong>.
</p>

<p align="center">
  <a href="#download--install">Download &amp; Install</a> ·
  <a href="#quick-start-3-steps">Quick Start</a> ·
  <a href="#documentation--guides">Guides</a> ·
  <a href="https://github.com/Saif-Sakib/copperlit/releases">GitHub Releases</a> ·
  <a href="https://saif-sakib.github.io/copperlit/">Web App</a>
</p>

---

<a id="desktop-app-recommended"></a>

## Download & Install

Pick your device below — no account is required to get started.

| Platform | What to Download | How to Install / Run |
| --- | --- | --- |
| **Windows 10 / 11** | `copperlit-windows-amd64.exe` *(x64)* or `copperlit-windows-arm64.exe` *(ARM64)* | Run the PowerShell installer below, or download the `.exe` from [Releases](https://github.com/Saif-Sakib/copperlit/releases) and double-click it. |
| **Linux (Ubuntu / Debian)** | `copperlit-linux-amd64.deb` | Download from [Releases](https://github.com/Saif-Sakib/copperlit/releases) and run `sudo apt install ./copperlit-linux-amd64.deb` *(or use the 1-liner below)*. |
| **Linux (Any Distro x86-64)** | `Copperlit-x86_64.AppImage` or `copperlit-linux-amd64.tar.gz` | Run the installer below, or `chmod +x Copperlit-x86_64.AppImage && ./Copperlit-x86_64.AppImage`. |
| **macOS (Apple Silicon)** | `copperlit-darwin-arm64.tar.gz` | Download & extract from [Releases](https://github.com/Saif-Sakib/copperlit/releases), then run `./copperlit` in Terminal. |
| **Android (8.0+)** | `copperlit-android.apk` | Download from [Releases](https://github.com/Saif-Sakib/copperlit/releases), open the `.apk` on your phone, allow unknown apps if prompted, and tap **Install**. |
| **Browser / iPhone (PWA)** | *No download needed* | Open the [Copperlit Web App](https://saif-sakib.github.io/copperlit/) and choose **Start without an account** (works offline). |

> **If [GitHub Releases](https://github.com/Saif-Sakib/copperlit/releases) has no tagged release yet:** open the latest successful run in [GitHub Actions](https://github.com/Saif-Sakib/copperlit/actions) to grab CI artifacts (`dist-windows`, `dist-linux-amd64`, `dist-android-apk`, and `dist-darwin-arm64` *(on release tags or manual runs)*), or follow [Build from Source](#build-from-source) below.

### Quick Terminal Installers (Desktop)

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.ps1 | iex
```

**Linux (Bash):**
```sh
curl -fsSL https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.sh | bash
```

Need troubleshooting, Gatekeeper/SmartScreen notes, or tray tips? See the [Desktop Installation Guide](guides/install.md) or [Android App Guide](guides/android.md).

---

## Quick Start (3 Steps)

1. **Start focusing right away** — Pick or create a **Study Topic** (or select any coding problem), choose **Stopwatch** or **Countdown**, and start the timer. Use **Glass Pill** (Windows, Linux, Android) or **Float Always-On-Top** (Desktop) to keep the live clock visible over other apps.
2. **Track Codeforces upsolving *(optional)*** — Open **Settings** (or **Queue** on Android), enter your Codeforces handle, and tap **Sync CF**. Copperlit imports problems, preserves your notes and manual deadlines, auto-marks Accepted solves, and schedules remaining problems at your daily pace.
3. **Sync across devices *(optional)*** — Connect **Google Drive Sync** on Desktop and Android for zero-backend private sync via your own Drive App Data folder (`copperlit-sync.json`), or export/import **JSON** and **CSV** backups anytime. See [Sync, Web App & Backups](guides/sync-and-backup.md).

---

## Features

- **Today** — Daily study-time goals, solve-count targets, recurring routines, and checklist tasks (Desktop).
- **Focus Timer & Floating Pill** — Stopwatch and countdown modes with overtime alerts, break tracking, click-through **Glass Pill** overlay, and pure-black **AOD Lock-Screen Mode** on Android.
- **Codeforces Queue** — Custom contest/index filters, priority sorting, problem notes, and automatic deadline scheduling starting tomorrow with **In Progress** problems first.
- **Dashboard** — Study streaks, solve streaks, topic breakdowns, recent sessions, and interactive 7-day charts.
- **Offline-First Privacy** — Zero developer backend or telemetry; data stays in local SQLite (`~/.local/share/copperlit/tracker.db`, `%APPDATA%\copperlit\tracker.db`, or on-device Android SQLite) unless you enable your own Google Drive or GitHub Gist sync.

---

## Documentation & Guides

Browse the [Documentation Hub](guides/README.md) or jump straight to a topic:

| Guide | What You'll Find |
| --- | --- |
| [Desktop Installation Guide](guides/install.md) | Windows, Linux (`.deb`, `AppImage`, `.tar.gz`), and macOS downloads, installers, shortcuts, and tray settings. |
| [Android App Guide](guides/android.md) | APK sideloading, USB installation, Glass Pill, AOD lock-screen focus mode, and Codeforces setup. |
| [Sync, Web App & Backups](guides/sync-and-backup.md) | Offline Web PWA usage, GitHub Gist sync, JSON/CSV backups, and database file locations. |
| [Google Drive Sync Guide](guides/google-drive-sync.md) | Zero-backend private sync setup between Copperlit Desktop and Android. |
| [Build, Test & Release Guide](guides/development.md) | Codebase layout, test suites, source builds, and release automation. |
| [Play Store Publishing Guide](guides/play-store-release.md) | Signing keystore, Play App Signing SHA-1 setup, and `.aab` bundle builds. |

---

## Build from Source

- **Linux:** `./install.sh --from-source` (requires Go 1.26+, Node.js 20+, GTK 3, and WebKit2GTK 4.1/4.0 dev headers; see [Linux prerequisites](guides/install.md#build-on-linux-from-source)).
- **Windows:** `.\install.ps1 -FromSource` (requires Go 1.26+ and Node.js 20+).
- **Android:** `make build-android-release` or `make install-android` (requires Java 21 and Android SDK Platform 36).

---

## License

MIT License — see [LICENSE](LICENSE).
