#!/usr/bin/env bash
set -euo pipefail

REPO="Saif-Sakib/copperlit"
BIN_DIR="${HOME}/.local/bin"
APP_DIR="${HOME}/.local/share/applications"
ICON_SVG_DIR="${HOME}/.local/share/icons/hicolor/scalable/apps"
ICON_PNG_DIR="${HOME}/.local/share/icons/hicolor/256x256/apps"
BIN_PATH="${BIN_DIR}/copperlit"
DESKTOP_PATH="${APP_DIR}/copperlit.desktop"
ICON_SVG_PATH="${ICON_SVG_DIR}/copperlit.svg"
ICON_PNG_PATH="${ICON_PNG_DIR}/copperlit.png"
LEGACY_BIN_PATH="${BIN_DIR}/upsolve-tracker"
LEGACY_DESKTOP_PATH="${APP_DIR}/upsolve-tracker.desktop"

MODE="auto"
for arg in "$@"; do
  case "$arg" in
    --from-source) MODE="source" ;;
    --release)     MODE="release" ;;
    -h|--help)
      echo "Usage: $0 [--from-source | --release]"
      echo "  --from-source  Build from local desktop/ sources and install to ~/.local/bin"
      echo "  --release      Download prebuilt binary from GitHub Releases"
      exit 0
      ;;
    *)
      echo "Unknown option '$arg'. Run with --help for usage." >&2
      exit 1
      ;;
  esac
done
if [ "$(uname -s)" != Linux ]; then
  echo "This installer is for Linux. See https://github.com/${REPO}#desktop-app-recommended for other platforms." >&2
  exit 1
fi

SCRIPT_SOURCE="${BASH_SOURCE[0]:-}"
SCRIPT_DIR=""
if [ -n "$SCRIPT_SOURCE" ] && [ -e "$SCRIPT_SOURCE" ]; then
  SCRIPT_DIR="$(cd "$(dirname "$SCRIPT_SOURCE")" && pwd)"
fi
if [ "$MODE" = "auto" ]; then
  if [ -n "$SCRIPT_DIR" ] && [ -f "${SCRIPT_DIR}/desktop/main.go" ]; then
    MODE="source"
  else
    MODE="release"
  fi
fi

mkdir -p "$BIN_DIR" "$APP_DIR" "$ICON_SVG_DIR" "$ICON_PNG_DIR"

install_desktop_entry() {
  local exec_path
  exec_path="$(printf '%s' "$BIN_PATH" | sed -e 's/\\/\\\\\\\\/g' -e 's/["`$]/\\\\&/g' -e 's/%/%%/g')"
  cat > "$DESKTOP_PATH" <<EOF
[Desktop Entry]
Version=1.0
Type=Application
Name=Copperlit
Comment=Daily planner and focus timer
Exec="${exec_path}"
Icon=copperlit
Terminal=false
Categories=Office;
Keywords=planner;study;focus;timer;codeforces;vjudge;upsolve;
StartupWMClass=copperlit
EOF
  chmod 0644 "$DESKTOP_PATH"
  if [ -f "$LEGACY_DESKTOP_PATH" ] &&
    { grep -Fxq "Exec=${LEGACY_BIN_PATH}" "$LEGACY_DESKTOP_PATH" ||
      grep -Fxq "Exec=${BIN_PATH}" "$LEGACY_DESKTOP_PATH" ||
      grep -Fxq "Exec=\"${exec_path}\"" "$LEGACY_DESKTOP_PATH"; }; then
    # Keep pinned launchers and existing commands pointing to the renamed app.
    if [ -f "$LEGACY_BIN_PATH" ] || [ -L "$LEGACY_BIN_PATH" ]; then
      ln -sfn copperlit "$LEGACY_BIN_PATH"
    fi
    cp "$DESKTOP_PATH" "$LEGACY_DESKTOP_PATH"
    printf 'NoDisplay=true\n' >> "$LEGACY_DESKTOP_PATH"
    if cmp -s "$ICON_SVG_PATH" "${ICON_SVG_DIR}/upsolve-tracker.svg"; then
      rm -f "${ICON_SVG_DIR}/upsolve-tracker.svg"
    fi
    if cmp -s "$ICON_PNG_PATH" "${ICON_PNG_DIR}/upsolve-tracker.png"; then
      rm -f "${ICON_PNG_DIR}/upsolve-tracker.png"
    fi
  fi
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$APP_DIR" >/dev/null 2>&1 || true
  fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -f -t "${HOME}/.local/share/icons/hicolor" >/dev/null 2>&1 || true
  fi
}

install_binary() {
  local staged
  staged="$(mktemp "${BIN_PATH}.XXXXXX")"
  if ! install -m 0755 "$1" "$staged" || ! mv -fT "$staged" "$BIN_PATH"; then
    rm -f "$staged"
    return 1
  fi
}

print_webkit_runtime_help() {
  echo "  - Ubuntu / Debian / Mint / Pop!_OS: sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0"
  echo "  - Arch / Manjaro:                   sudo pacman -S gtk3 webkit2gtk-4.1"
  echo "  - Fedora:                           sudo dnf install gtk3 webkit2gtk4.1"
  echo "  - openSUSE:                         sudo zypper install libgtk-3-0 libwebkit2gtk-4_1-0"
}

if [ "$MODE" = "source" ]; then
  if [ -z "$SCRIPT_DIR" ] || [ ! -f "${SCRIPT_DIR}/desktop/main.go" ]; then
    echo "Error: --from-source requires the Copperlit source checkout." >&2
    exit 1
  fi
  echo "==> Checking build dependencies..."
  for cmd in go node npm pkg-config; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      echo "Error: '$cmd' is required to build from source." >&2
      exit 1
    fi
  done

  BUILD_TAGS="desktop,production"
  if pkg-config --exists webkit2gtk-4.1 gtk+-3.0; then
    BUILD_TAGS="desktop,production,webkit2_41"
  elif pkg-config --exists webkit2gtk-4.0 gtk+-3.0; then
    echo "    Detected webkit2gtk-4.0 (legacy fallback mode)."
  else
    echo "Error: GTK 3 and WebKit2GTK (4.1 or 4.0) development headers are required." >&2
    echo "Install them for your distro:" >&2
    echo "  - Arch / Manjaro:                   sudo pacman -S gtk3 webkit2gtk-4.1" >&2
    echo "  - Ubuntu / Debian / Mint / Pop!_OS: sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev" >&2
    echo "  - Older Ubuntu 20.04 / Debian 11:   sudo apt install libgtk-3-dev libwebkit2gtk-4.0-dev" >&2
    echo "  - Fedora:                           sudo dnf install gtk3-devel webkit2gtk4.1-devel" >&2
    echo "  - openSUSE:                         sudo zypper install gtk3-devel webkit2gtk3-devel" >&2
    exit 1
  fi

  echo "==> Building frontend..."
  (cd "${SCRIPT_DIR}/desktop/frontend" && npm ci && npm run build)

  echo "==> Compiling native copperlit binary (${BUILD_TAGS})..."
  mkdir -p "${SCRIPT_DIR}/desktop/build/bin"
  (cd "${SCRIPT_DIR}/desktop" && go build -tags "${BUILD_TAGS}" -ldflags="-s -w" -o build/bin/copperlit .)

  install_binary "${SCRIPT_DIR}/desktop/build/bin/copperlit"
  install -m 0644 "${SCRIPT_DIR}/desktop/build/appicon.svg" "$ICON_SVG_PATH"
  if [ -f "${SCRIPT_DIR}/desktop/build/appicon.png" ]; then
    install -m 0644 "${SCRIPT_DIR}/desktop/build/appicon.png" "$ICON_PNG_PATH"
  fi
  install_desktop_entry
else
  ARCH="$(uname -m)"
  case "$ARCH" in
    x86_64|amd64)  ASSET="copperlit-linux-amd64.tar.gz" ;;
    *)
      echo "Unsupported architecture '$ARCH' for prebuilt download. Clone the repo and run './install.sh --from-source'." >&2
      exit 1
      ;;
  esac
  for cmd in curl sha256sum tar; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      echo "Error: '$cmd' is required to install a release." >&2
      exit 1
    fi
  done

  TMP_DIR="$(mktemp -d)"
  trap 'rm -rf "$TMP_DIR"' EXIT

  RELEASE_URL="https://github.com/${REPO}/releases/latest/download"
  echo "==> Fetching published checksums from GitHub (${REPO})..."
  if ! curl -fsSL "${RELEASE_URL}/SHA256SUMS.txt" -o "${TMP_DIR}/SHA256SUMS.txt"; then
    echo "Error: Could not download checksums. See https://github.com/${REPO}/releases or build from a source checkout with ./install.sh --from-source." >&2
    exit 1
  fi
  CHECKSUM="$(awk -v asset="$ASSET" '$2 == asset || $2 == "*" asset {print $1}' "${TMP_DIR}/SHA256SUMS.txt")"
  if [[ ! "$CHECKSUM" =~ ^[[:xdigit:]]{64}$ ]]; then
    echo "Error: The release lacks a valid checksum for '${ASSET}'." >&2
    exit 1
  fi

  echo "==> Downloading ${ASSET}..."
  curl -fsSL "${RELEASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}"
  if ! (cd "$TMP_DIR" && printf '%s  %s\n' "$CHECKSUM" "$ASSET" | sha256sum -c -); then
    echo "Error: Release download failed checksum verification. Download the current release again." >&2
    exit 1
  fi
  tar -xzf "${TMP_DIR}/${ASSET}" -C "$TMP_DIR"

  install_binary "${TMP_DIR}/copperlit"
  if [ -f "${TMP_DIR}/copperlit.svg" ]; then
    install -m 0644 "${TMP_DIR}/copperlit.svg" "$ICON_SVG_PATH"
  fi
  if [ -f "${TMP_DIR}/copperlit.png" ]; then
    install -m 0644 "${TMP_DIR}/copperlit.png" "$ICON_PNG_PATH"
  fi
  install_desktop_entry

  if command -v ldconfig >/dev/null 2>&1; then
    if ! ldconfig -p 2>/dev/null | grep -F "libwebkit2gtk-4.1.so.0" >/dev/null; then
      echo ""
      echo "Warning: libwebkit2gtk-4.1.so.0 was not found in the runtime linker cache."
      echo "Install WebKit2GTK 4.1 before running copperlit:"
      print_webkit_runtime_help
    fi
  fi
fi

echo "==> Installed successfully!"
echo "    Binary:  ${BIN_PATH}"
echo "    Desktop: ${DESKTOP_PATH}"
echo "    Verify:  copperlit --version"

if command -v pgrep >/dev/null 2>&1 &&
  { pgrep -x copperlit >/dev/null 2>&1 || pgrep -x upsolve-tracker >/dev/null 2>&1; }; then
  echo ""
  echo "A planner instance is running. Quit it from the tray and reopen Copperlit to load this build."
fi

case ":${PATH}:" in
  *":${BIN_DIR}:"*) ;;
  *)
    echo ""
    echo "Note: ${BIN_DIR} is not in your PATH. Add it to ~/.bashrc or ~/.zshrc:"
    echo "  export PATH=\"\$HOME/.local/bin:\$PATH\""
    ;;
esac
