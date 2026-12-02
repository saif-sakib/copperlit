# Install Copperlit Desktop

[Overview](../README.md) · [All Guides](README.md) · [Android Setup](android.md) · [Sync & Backups](sync-and-backup.md)

Download the build for your operating system from [GitHub Releases](https://github.com/Saif-Sakib/copperlit/releases). Every tagged release includes `SHA256SUMS.txt` for checksum verification.

> If no tagged release has been published yet, you can either download a workflow artifact from [GitHub Actions](https://github.com/Saif-Sakib/copperlit/actions) or use the source build instructions below.

---

## Quick Picker: Which File Should I Download?

| OS | Recommended Download | Easiest Install |
| --- | --- | --- |
| **Windows 10 / 11 (x64)** | `copperlit-windows-amd64.exe` (or `.zip`) | Run the PowerShell 1-liner below, or double-click `copperlit-windows-amd64.exe`. |
| **Windows 10 / 11 (ARM64)** | `copperlit-windows-arm64.exe` | Run the PowerShell 1-liner below, or double-click `copperlit-windows-arm64.exe`. |
| **Ubuntu / Debian / Mint** | `copperlit-linux-amd64.deb` | `sudo apt install ./copperlit-linux-amd64.deb` |
| **Other Linux (x86-64)** | `Copperlit-x86_64.AppImage` or `copperlit-linux-amd64.tar.gz` | Run the bash 1-liner below, or `chmod +x Copperlit-x86_64.AppImage && ./Copperlit-x86_64.AppImage`. |
| **macOS (Apple Silicon)** | `copperlit-darwin-arm64.tar.gz` | Extract archive and run `./copperlit`. |

Looking for mobile? See the [Android App Guide](android.md) or [Web App](https://saif-sakib.github.io/copperlit/).

---

## Windows 10 and 11

**Automatic installer (recommended):** verifies the release checksum, installs to `%LOCALAPPDATA%\Programs\Copperlit`, and creates a Start Menu shortcut:

```powershell
irm https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.ps1 | iex
```

**Manual download:** download `copperlit-windows-amd64.exe` (standard 64-bit PCs) or `copperlit-windows-arm64.exe` (ARM PCs) from [GitHub Releases](https://github.com/Saif-Sakib/copperlit/releases).
- Release binaries are currently unsigned, so Windows SmartScreen may prompt on first run — choose **More info → Run anyway**.
- Install the [Microsoft Edge WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) if Windows asks for it (already preinstalled on Windows 11 and modern Windows 10).

### Build on Windows from Source

Install [Go 1.26+](https://go.dev/dl/) and [Node.js 20+](https://nodejs.org/en/download), then run:

```powershell
git clone https://github.com/Saif-Sakib/copperlit.git
cd copperlit
.\install.ps1 -FromSource
```

Add `-DesktopShortcut` if you also want a Desktop icon.

---

## Linux (x86-64)

Prebuilt downloads require **glibc 2.35+**, **GTK 3**, and **WebKit2GTK 4.1**. On ARM64 Linux or older distributions, build from source with `./install.sh --from-source`.

**Automatic installer (recommended):** verifies checksum, installs into `~/.local/bin/copperlit`, and registers a desktop launcher:

```sh
curl -fsSL https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.sh | bash
```

**Manual downloads:**

| File | How to install / run |
| --- | --- |
| `copperlit-linux-amd64.deb` | On Ubuntu 22.04+, Debian 12+, Pop!_OS, or Linux Mint: `sudo apt install ./copperlit-linux-amd64.deb` |
| `Copperlit-x86_64.AppImage` | `chmod +x Copperlit-x86_64.AppImage && ./Copperlit-x86_64.AppImage` (if FUSE is missing, pass `--appimage-extract-and-run`) |
| `copperlit-linux-amd64.tar.gz` | `tar -xzf copperlit-linux-amd64.tar.gz && ./copperlit` |

### Build on Linux from Source

Install [Go 1.26+](https://go.dev/dl/), [Node.js 20+](https://nodejs.org/en/download), and your distro's GTK3 + WebKit2GTK dev packages:

- **Arch / Manjaro:** `sudo pacman -S base-devel gtk3 webkit2gtk-4.1`
- **Ubuntu / Debian / Mint / Pop!_OS:** `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`
- **Fedora:** `sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel`
- **openSUSE:** `sudo zypper install gcc pkg-config gtk3-devel webkit2gtk3-devel`

```sh
git clone https://github.com/Saif-Sakib/copperlit.git
cd copperlit
./install.sh --from-source
```

### Linux Tray & Display Tips

- **Background tray:** With a system tray host (GNOME users can enable the *AppIndicator and KStatusNotifierItem Support* extension), closing or minimizing hides Copperlit to the tray so timers keep running with minimal memory.
- **GPU / Wayland tweaks:** Try `COPPERLIT_WEBVIEW_ACCELERATION=1 copperlit` for WebKit GPU acceleration, or `WEBKIT_DISABLE_DMABUF_RENDERER=1 copperlit` if an NVIDIA Wayland setup shows a blank window.

---

## macOS (Apple Silicon)

1. Download `copperlit-darwin-arm64.tar.gz` from [GitHub Releases](https://github.com/Saif-Sakib/copperlit/releases).
2. Extract it and run `./copperlit` from Terminal.
3. Because the release binary is currently unsigned, macOS Gatekeeper may block first launch — allow it in **System Settings → Privacy & Security**, or run:
   ```sh
   xattr -d com.apple.quarantine ./copperlit
   ```
- **Float Always-On-Top** works on macOS; the click-through **Glass Pill** overlay is Linux and Windows only.

---

## Desktop Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `Ctrl+K` | Open the command palette |
| `Ctrl+R` | Sync now |
| `Ctrl+H` | Hide to tray or minimize |
| `/` | Focus Tracker search |
| `Space` | Start or pause the timer (in Timer view) |
| `1` – `5` | Switch between Today, Tracker, Dashboard, Timer, and Settings |
| `Ctrl++`, `Ctrl+-`, `Ctrl+0` | Adjust or reset zoom |

Use **Float Always-On-Top** in the Timer view to keep a compact floating timer above other windows.
