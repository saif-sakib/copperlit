# Codeforces Upsolve Tracker

A lightweight, fast native desktop application (plus the original Google Sheets edition) for the Codeforces problems you *almost* solved — Div. 2, Div. 1 + Div. 2, and Educational rounds, positions C and D.

It pulls unsolved problems from Codeforces (and optionally Vjudge), schedules them across future days at your own pace, tracks streaks and rating progress, gives you an **Always-On-Top floating timer** plus a **Pomodorolm-style system tray watch**, and reconciles solved/unsolved state in both directions on sync.

---

## Desktop App (Recommended)

Built with **Go + Wails (native WebKitGTK / Edge WebView2 / WKWebView) + SQLite + Preact** — single self-contained executable (~15–16 MB), instant startup, and ~40–60 MB RAM footprint (no bundled Chromium).

### Install on Windows (Windows 10 & 11 — x64 & ARM64)

1. **Direct / Portable**: Download `upsolve-tracker-windows-amd64.exe` (or `upsolve-tracker-windows-arm64.exe` / `upsolve-tracker-windows-amd64.zip`) from **GitHub Releases** and double-click to run.
2. **One-line PowerShell Installer** (installs to `%LOCALAPPDATA%\Programs\UpsolveTracker` and creates a Start Menu shortcut without admin privileges):

```powershell
irm https://raw.githubusercontent.com/Saif-Sakib/upsolve_tracker/main/install.ps1 | iex
```

Or build locally on Windows from source (with Go 1.24+ & Node.js 20+ installed):

```powershell
.\install.ps1 -FromSource -DesktopShortcut
```

> **Note**: Uses the built-in **Microsoft Edge WebView2 Runtime** (preinstalled on Windows 11 and modern Windows 10; if absent, `install.ps1` prints the Microsoft download link).

### Install on Linux (Ubuntu, Debian, Mint, Pop!_OS, Arch, Manjaro, Fedora, openSUSE)

Choose any option from **GitHub Releases**:
- **Universal AppImage (all major distros)**: Download `Upsolve-Tracker-x86_64.AppImage`, `chmod +x`, and run `./Upsolve-Tracker-x86_64.AppImage`.
- **Ubuntu 22.04+ / Debian 12+ / Mint 21+ / Pop!_OS (`.deb`)**: `sudo apt install ./upsolve-tracker-linux-amd64.deb`
- **Quick User Install (`~/.local/bin` + desktop icon)**:

```bash
curl -fsSL https://raw.githubusercontent.com/Saif-Sakib/upsolve_tracker/main/install.sh | bash
```

### Build & Install from Source on Linux

Prerequisites: **Go 1.24+**, **Node.js 20+**, `pkg-config`, GTK 3, and WebKit2GTK (`webkit2gtk-4.1`, or `webkit2gtk-4.0` automatically detected on older distros like Ubuntu 20.04 / Debian 11):
- **Arch / Manjaro**: `sudo pacman -S go nodejs npm gtk3 webkit2gtk-4.1`
- **Ubuntu / Debian / Mint / Pop!_OS**: `sudo apt install golang-go nodejs npm pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`
- **Fedora**: `sudo dnf install golang nodejs pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel`
- **openSUSE**: `sudo zypper install go nodejs pkg-config gtk3-devel webkit2gtk3-devel`

```bash
git clone https://github.com/Saif-Sakib/upsolve_tracker.git
cd upsolve_tracker
./install.sh --from-source
```

This compiles the native binary, installs `upsolve-tracker` into `~/.local/bin/`, and registers the SVG/PNG icons and launcher entry (`~/.local/share/applications/upsolve-tracker.desktop`).

### macOS (`Apple Silicon`)

Download `upsolve-tracker-darwin-arm64.tar.gz` from **GitHub Releases**, extract, and run `./upsolve-tracker` (first launch on unsigned macOS binaries may require Right-Click → Open).

### Linux Desktop Environment Tips

- **GNOME**: Stock GNOME removes system tray icons by default. Install the *AppIndicator and KStatusNotifierItem Support* extension to keep the Pomodorolm tray watch visible; if no tray host is detected, the app automatically falls back to normal taskbar minimize/close so the window is never hidden without a way back.
- **NVIDIA + Wayland blank window**: Launch with `WEBKIT_DISABLE_DMABUF_RENDERER=1 upsolve-tracker`.

---

### Desktop Features

- **Problem Tracker**: Instant search (`/`), filter pills (`Active`, `All`, `In Progress`, `Overdue`, `Due ≤3d`, `Solved`), rating band filter, inline status updates, and slide-over notes & time inspector.
- **Universal Daily Study & Upsolve Timer + Dashboard**:
  - Track **any study subject** (e.g., *Backend Study*, *System Design*, or your own color-coded custom topics) alongside Codeforces problems in the Stopwatch/Countdown timer, Floating Mini-HUD, System Tray, and **+ Log Study Time** modal.
  - **Dashboard Analytics**: Daily study hours vs configurable daily study goal, study streaks (across both custom study and CF solves), Today/Week breakdown by subject, stacked 14-day hours bar chart (Codeforces vs Other Study) + 14-day solves toggle, 12-week Hours/Solves heatmap, recent study session log, CF rating-band distribution, and backlog clear estimate.
- **Two-Way Codeforces + Vjudge Sync**: Pulls unsolved Div. 2 / Div. 1+2 / Educational problems (including sibling Div. 1/2 rounds), marks newly AC problems as `Solved`, and reverts any falsely marked `Solved` problems back to `Todo` if Codeforces/Vjudge shows no accepted submission.
- **Smart Daily Planner**: Assigns `Do By` dates from tomorrow onward at your daily pace (`Problems per day`). Supports **Newest contest first**, **Hard → Easy**, **Easy → Hard**, and deterministic **Random shuffle**.
- **Pomodorolm-Style System Tray Watch & Floating HUD**:
  - Minimizing (`_`) or closing (`X`) hides the window to your system tray while keeping the watch running. **Left-click** toggles Show/Hide window (or Start/Pause timer if configured in Settings); **right-click** opens quick controls (*Show/Hide*, *Float HUD*, *Start/Pause*, *Save*, *Save & Mark Solved*, *Reset*, *Sync*, *Quit*).
  - **📌 Float Always-On-Top** shrinks the window into a compact `332×186` HUD above your code editor / browser.
- **Offline-First Mobile PWA & Multi-Device Cloud Sync (works when PC is off!)**:
  - **Cloud Sync (Private GitHub Gist)**: Click **📱** in the sidebar footer (or Settings → *Phone & Cloud Sync*) and connect a GitHub PAT (`gist` scope) to sync problems, study topics, sessions, goals, and deletions across your phone, Linux PC, and Windows PC through your own private GitHub Gist.
  - **Offline-First Mobile App (`docs/`)**: Hosted over HTTPS via GitHub Pages (Repository **Settings → Pages → `main` / `/docs`** → `https://saif-sakib.github.io/upsolve_tracker/`). Scan the 1-tap QR code on your phone and **Install / Add to Home Screen** — it runs completely offline even when your PC is turned off, and automatically merges changes when back online.
  - **LAN / Tailscale Live PC Remote**: Toggle the local server for live PC timer control over Wi-Fi or Tailscale (with automatic offline queue fallback if connection drops). If your desktop firewall blocks the port, open it once:
    - Ubuntu / Debian / Arch / Manjaro (`ufw`): `sudo ufw allow 18421/tcp`
    - Fedora / RHEL (`firewalld`): `sudo firewall-cmd --add-port=18421/tcp --permanent && sudo firewall-cmd --reload`
    - Windows (Admin PowerShell): `New-NetFirewallRule -DisplayName "Upsolve Tracker Remote" -Direction Inbound -LocalPort 18421 -Protocol TCP -Action Allow -Profile Private`
- **UI Zoom (`75%–175%`) & Shortcuts**: `Ctrl++ / Ctrl+- / Ctrl+0` (or `Ctrl + Mouse Wheel`) zoom slider · `Ctrl+K` Command Palette · `Ctrl+R` Sync Now · `Ctrl+H` Hide to Tray · `/` Focus Search · `1–4` Switch Tabs.

---

## Google Sheets + Apps Script Edition

The original Google Sheets tracker lives in `src/` and works without installing anything locally.

### Install (clasp)

```bash
npm install -g @google/clasp
clasp login
cp .clasp.json.example .clasp.json     # paste your Script ID into it
clasp push
```

Get the Script ID from **Extensions → Apps Script → Project Settings**, or paste the `.gs` and `.html` files from `src/` manually in the Apps Script editor.

Reload the spreadsheet and run **🚀 CF Tracker → 🛠 Rebuild sheets & formatting**, set your handle on **Settings**, and hit **🔄 Sync Now**.

---

## How Dates & Color Coding Work

- **"Do By" is the day you plan to solve that problem.** Problems are handed out from tomorrow forward at your daily pace (`Problems per day`), with **In Progress** problems jumping to the front.
- **Color Budget**:
  - **Problem name + rating**: Official Codeforces rating band colors.
  - **Red "Do By"**: Past your planned day.
  - **Amber "Do By"**: Due today or within 3 days.
  - **Status chip**: Blue = `In Progress` · Green = `Solved` · Grey = `Skipped`.
  - **Struck out / muted**: Solved or skipped problems recede out of the way.

## Your Data & Privacy

- All desktop data is stored locally in SQLite (`~/.local/share/upsolve-tracker/tracker.db` on Linux, `%APPDATA%\upsolve-tracker\tracker.db` on Windows, `~/Library/Application Support/upsolve-tracker/tracker.db` on macOS).
- Your notes, manual deadlines, and logged minutes are preserved locally across syncs.
