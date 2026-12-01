# Install Copperlit

[Project overview](../README.md) · [Desktop downloads](https://github.com/Saif-Sakib/copperlit/releases) · [Phone setup](phone-and-data.md)

Download the file for your operating system from GitHub Releases. Each release includes `SHA256SUMS.txt`. If the release list is empty, use the hosted app or follow the source build steps below.

## Windows 10 and 11

Download `copperlit-windows-amd64.exe` for x64 or `copperlit-windows-arm64.exe` for ARM64. The portable executable runs as your standard user. Because release builds are currently unsigned, Windows SmartScreen may ask you to choose **More info → Run anyway** on first launch (both the PowerShell installer and `SHA256SUMS.txt` verify file integrity). Install the WebView2 Runtime if Windows asks for it. [Microsoft WebView2](https://developer.microsoft.com/microsoft-edge/webview2/)

The PowerShell installer checks the downloaded file against the release checksum. It installs to `%LOCALAPPDATA%\Programs\Copperlit` and creates a Start Menu shortcut.

```powershell
irm https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.ps1 | iex
```

### Build on Windows

Install Go 1.26 or later and Node.js 20 or later with npm. From the source checkout, run the installer with `-FromSource`. Add `-DesktopShortcut` if you want a Desktop icon.

```powershell
.\install.ps1 -FromSource
```

## Linux x86-64

The prebuilt Linux downloads target `x86-64` and require glibc 2.35 or later, GTK 3, and WebKit2GTK 4.1. On ARM64 Linux or older distributions, use `./install.sh --from-source` below.

| Download | How to use it |
| --- | --- |
| `copperlit-linux-amd64.deb` | On Ubuntu 22.04+, Debian 12+, and compatible distributions, run `sudo apt install ./copperlit-linux-amd64.deb`. |
| `Copperlit-x86_64.AppImage` | Run `chmod +x Copperlit-x86_64.AppImage`, then `./Copperlit-x86_64.AppImage`. Without FUSE, add `--appimage-extract-and-run`. |
| `copperlit-linux-amd64.tar.gz` | Extract and run `./copperlit`, or use the user installer below. |

The user installer verifies the release archive, installs into `~/.local/bin`, and adds an application launcher.

```sh
curl -fsSL https://raw.githubusercontent.com/Saif-Sakib/copperlit/main/install.sh | bash
```

### Build on Linux

Install Go 1.26 or later and Node.js 20 or later with npm. The source build detects WebKit2GTK 4.1 and falls back to 4.0 when available. [Go downloads](https://go.dev/dl/) · [Node.js downloads](https://nodejs.org/en/download)

- **Arch or Manjaro** — `sudo pacman -S base-devel gtk3 webkit2gtk-4.1`
- **Ubuntu, Debian, Mint, or Pop!_OS** — `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`
- **Fedora** — `sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel`
- **openSUSE** — `sudo zypper install gcc pkg-config gtk3-devel webkit2gtk3-devel`

```sh
git clone https://github.com/Saif-Sakib/copperlit.git
cd copperlit
./install.sh --from-source
```

### Linux tray and display

- With a working system tray, closing or minimizing the window can keep the timer running in the background. GNOME users can enable AppIndicator and KStatusNotifierItem Support. Without a tray host, the app uses the taskbar and normal window closing.
- With a tray host, the app releases the hidden window and WebKit once idle. Tray controls or the application launcher reopen it. Ongoing edits and file dialogs keep the window loaded.
- To try WebKit GPU acceleration, run `COPPERLIT_WEBVIEW_ACCELERATION=1 copperlit`. For a blank window on NVIDIA with Wayland, try `WEBKIT_DISABLE_DMABUF_RENDERER=1 copperlit`.

## Apple Silicon macOS

Download and extract `copperlit-darwin-arm64.tar.gz`, then run `./copperlit` from Terminal. Because the release binary is currently unsigned, macOS Gatekeeper may block first launch — allow it under **System Settings → Privacy & Security** or run `xattr -d com.apple.quarantine ./copperlit` in Terminal. **Float Always-On-Top** works on macOS; the click-through **Glass Pill** overlay is Linux and Windows only.

## Desktop shortcuts

| Shortcut | Action |
| --- | --- |
| `Ctrl+K` | Open the command palette |
| `Ctrl+R` | Sync now |
| `Ctrl+H` | Hide to tray or minimize |
| `/` | Focus Tracker search |
| `Space` | Start or pause the timer (in Timer view) |
| `1` through `5` | Open Today, Tracker, Dashboard, Timer, or Settings |
| `Ctrl++`, `Ctrl+-`, `Ctrl+0` | Adjust or reset zoom |

Use **Float Always-On-Top** in the Timer view to keep a compact timer above other windows.
