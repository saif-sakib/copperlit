# Copperlit

A lightweight daily planner and focus timer for goals, study, and coding practice.

Plan recurring study goals, set a smaller target for busy days, and log progress with the floating timer. The Tracker pulls problems from Codeforces and Vjudge and schedules practice at your pace.

---

## Use on a phone or in a browser

Everyone can open the same hosted Copperlit app. Open it once while online and choose **Start without an account**. The timer and study log are stored in your browser and work offline after the app loads. [Open Copperlit](https://saif-sakib.github.io/copperlit/)

Add a Home screen icon through your browser’s install menu, or continue in the browser. On a Samsung Galaxy, touch and hold a blank area on your Home screen, tap **Settings**, and turn off **Lock Home screen layout** before retrying. [Samsung Home screen guide](https://www.samsung.com/us/support/answer/ANS10001898/)

For automatic cloud sync across devices, connect your own GitHub account under **Sync**. To control a desktop over the same Wi-Fi without an account, enable **LAN Live PC Remote** on that desktop and open its pairing link on your phone.

## Desktop App (Recommended)

Built with **Go + Wails + SQLite + Preact**. The executable uses the operating system’s WebView, and the desktop loads charts and settings when you open them.

Download published installers and `SHA256SUMS.txt` from the release list. If it is empty, build from source or use the mobile app. [GitHub Releases](https://github.com/Saif-Sakib/copperlit/releases) · [Mobile app](https://saif-sakib.github.io/copperlit/)

### Install on Windows (Windows 10 & 11 — x64 & ARM64)

1. **Portable** — Download `copperlit-windows-amd64.exe` for x64 or `copperlit-windows-arm64.exe` for ARM64, then double-click it.
2. **PowerShell installer** — Downloads and verifies the release, installs to `%LOCALAPPDATA%\Programs\Copperlit`, and creates a Start Menu shortcut. Administrator access is unnecessary.

```powershell
irm https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.ps1 | iex
```

Or build locally on Windows from source (with Go 1.26+ & Node.js 20+ installed):

```powershell
.\install.ps1 -FromSource -DesktopShortcut
```

Copperlit requires [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/).

### Install on Linux (x86-64)

Release builds require glibc 2.35 or later, GTK 3, and WebKit2GTK 4.1.

- **AppImage** — Download `Copperlit-x86_64.AppImage`, make it executable with `chmod +x Copperlit-x86_64.AppImage`, then run it. On systems without FUSE, run `./Copperlit-x86_64.AppImage --appimage-extract-and-run`.
- **Ubuntu 22.04+, Debian 12+, and compatible distributions** — Run `sudo apt install ./copperlit-linux-amd64.deb` to install Copperlit and its runtime dependencies.
- **Quick user install** — Installs to `~/.local/bin` and adds a desktop launcher.

```bash
curl -fsSL https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.sh | bash
```

### Build & Install from Source on Linux

Install **Go 1.26+** and **Node.js 20+** with npm. Check `go version` and `node --version` before building. [Go downloads](https://go.dev/dl/) · [Node.js downloads](https://nodejs.org/en/download)

Install your distribution’s GTK 3 and WebKit2GTK development packages. The source build detects WebKit2GTK 4.1 or 4.0.

- **Arch / Manjaro** — `sudo pacman -S base-devel gtk3 webkit2gtk-4.1`
- **Ubuntu / Debian / Mint / Pop!_OS** — `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`
- **Fedora** — `sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel`
- **openSUSE** — `sudo zypper install gcc pkg-config gtk3-devel webkit2gtk3-devel`

```bash
git clone https://github.com/Saif-Sakib/copperlit.git
cd copperlit
./install.sh --from-source
```

This compiles the native binary, installs `copperlit` into `~/.local/bin/`, and registers the SVG/PNG icons and launcher entry (`~/.local/share/applications/copperlit.desktop`).

### macOS (`Apple Silicon`)

Download `copperlit-darwin-arm64.tar.gz` from **GitHub Releases**, extract it, and run `./copperlit`. The current build produces an unsigned executable, which macOS may block on first launch.

### Linux Desktop Environment Tips

- **GNOME**: Stock GNOME removes system tray icons by default. Install the *AppIndicator and KStatusNotifierItem Support* extension to keep the Pomodorolm tray watch visible; if no tray host is detected, the app automatically falls back to normal taskbar minimize/close so the window is never hidden without a way back.
- **Tray memory**: With a tray host, minimizing or hiding the planner releases the desktop window and WebKit once the window is idle. The tray timer, notifications, sync, and LAN remote continue in the background. Use the tray or application launcher to reopen the planner. Open editors and file dialogs keep their window loaded so you can resume them.
- **WebKit acceleration**: The Linux planner uses software rendering by default. Launch with `COPPERLIT_WEBVIEW_ACCELERATION=1 copperlit` if your system renders more smoothly with WebKit acceleration.
- **NVIDIA + Wayland blank window**: Launch with `WEBKIT_DISABLE_DMABUF_RENDERER=1 copperlit`.

---

### Desktop Features

- **Today plan**: Add study-time targets by subject, solve-count goals, a tracked problem, and checklist tasks in the same daily routine. Schedule a goal once, daily, on weekdays, or on selected days. Saved timer sessions and solved problems update the plan automatically. Set a smaller target for busy days and start with a focus block of up to 10 minutes. Move one-time tasks to tomorrow or skip a repeat for the day. Routines are stored on the desktop, included in JSON backups, and available in **Today** on a phone connected via LAN remote.
- **Problem Tracker**: Search the entire backlog (`/`), filter by status, rating, or deadline, and edit statuses and notes. The list shows 50 problems per page and keeps your filters when you switch tabs. Add a Codeforces problem by link or key even while offline.
- **Universal Daily Study & Upsolve Timer + Dashboard**:
  - Track **any study subject** (e.g., *Backend Study*, *System Design*, or your own color-coded custom topics) alongside Codeforces problems in the Stopwatch/Countdown timer, Floating Mini-HUD, System Tray, and **+ Log Study Time** modal.
  - **Dashboard Analytics**: Daily study hours vs configurable daily study goal, study streaks (across both custom study and CF solves), Today/Week breakdown by subject, stacked 14-day hours bar chart (Codeforces vs Other Study) + 14-day solves toggle, 12-week Hours/Solves heatmap, recent study session log, CF rating-band distribution, and backlog clear estimate.
- **Two-Way Codeforces + Vjudge Sync**: Pulls unsolved Div. 2 / Div. 1+2 / Educational problems and reconciles accepted submissions across sibling rounds. With auto-solve enabled, reverts unmatched solves only after the relevant histories were checked. Deleted problems stay out of the backlog until you add them again.
- **Smart Daily Planner**: Assigns `Do By` dates from tomorrow onward at your daily pace (`Problems per day`). Supports **Newest contest first**, **Hard → Easy**, **Easy → Hard**, and deterministic **Random shuffle**.
- **Pomodorolm-Style System Tray Watch & Floating HUD**:
  - Minimizing (`_`) or closing (`X`) hides the window to your system tray while keeping the watch running. **Left-click** toggles Show/Hide window (or Start/Pause timer if configured in Settings); **right-click** opens quick controls (*Show/Hide*, *Float HUD*, *Start/Pause*, *Save*, *Save & Mark Solved*, *Reset*, *Sync*, *Quit*).
  - **📌 Float Always-On-Top** shrinks the window into a compact `332×186` HUD above your code editor / browser.
- **Phone & Cloud Sync**
  - **Cloud sync** — Connect a GitHub token with `gist` permission under **Settings → Phone & Cloud Sync**. Scan the desktop QR code and tap **Connect Cloud Sync** on your phone to sync problems, study topics, sessions, and the daily study target. Keep the pairing code and its URL private because both contain the token. Anyone with the secret Gist link can read its contents. [GitHub’s guide to secret Gists](https://docs.github.com/en/get-started/writing-on-github/editing-and-sharing-content-with-gists/creating-gists)
  - **LAN or Tailscale remote** — Turn on the local server to control the PC timer and use its daily plan. An open phone tab can queue supported changes if the connection drops. The LAN connection uses HTTP. Use it on your trusted local network or via Tailscale. If a firewall blocks the connection, allow TCP port `18421` from your local network.
    - Ubuntu / Debian / Arch / Manjaro (`ufw`): `sudo ufw allow 18421/tcp`
    - Fedora / RHEL (`firewalld`): `sudo firewall-cmd --add-port=18421/tcp --permanent && sudo firewall-cmd --reload`
    - Windows (Admin PowerShell): `New-NetFirewallRule -DisplayName "Copperlit Remote" -Direction Inbound -LocalPort 18421 -Protocol TCP -Action Allow -Profile Private`
- **UI Zoom (`75%–175%`) & Shortcuts**: `Ctrl++ / Ctrl+- / Ctrl+0` (or `Ctrl + Mouse Wheel`) zoom slider · `Ctrl+K` Command Palette · `Ctrl+R` Sync Now · `Ctrl+H` Hide to Tray · `/` Focus Search · `1–4` Tracker, Dashboard, Timer, and Settings · `5` Today.

---

## Google Sheets + Apps Script Edition (Legacy / Standalone)

The original spreadsheet edition is archived in [legacy/google-sheets/](legacy/google-sheets/README.md) with its `clasp` setup instructions if you prefer a zero-install Google Sheets version.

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

- Fresh installs store desktop data in SQLite under the Copperlit folder (`~/.local/share/copperlit/tracker.db` on Linux, `%APPDATA%\copperlit\tracker.db` on Windows, `~/Library/Application Support/copperlit/tracker.db` on macOS).
- Upgrades reopen the existing database and retain phone pairing and saved credentials. **Open Data Folder** in Settings shows the active profile.
- Your notes, manual deadlines, and logged minutes are preserved locally across syncs.
