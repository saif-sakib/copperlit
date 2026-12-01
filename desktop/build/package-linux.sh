#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
out_dir="$PWD/out"
stage_dir="$(mktemp -d)"
trap 'rm -rf -- "$stage_dir"' EXIT
mkdir -p "$out_dir"

ldflags="-s -w"
if [[ -n "${COPPERLIT_VERSION:-}" ]]; then
  ldflags+=" -X $(go list -m)/internal/model.AppVersion=$COPPERLIT_VERSION"
fi
go build -tags "desktop,production,webkit2_41" -ldflags "$ldflags" -o "$stage_dir/copperlit" .
version="$("$stage_dir/copperlit" --version)"
echo "$version"
version="${version#copperlit }"
"$stage_dir/copperlit" --self-test
cp build/appicon.svg "$stage_dir/copperlit.svg"
cp build/appicon.png "$stage_dir/copperlit.png"
tar -C "$stage_dir" -czf "$out_dir/copperlit-linux-amd64.tar.gz" copperlit copperlit.svg copperlit.png

deb_dir="$stage_dir/deb-pkg"
mkdir -p "$deb_dir/DEBIAN" "$deb_dir/usr/share/applications"
cat > "$deb_dir/DEBIAN/control" <<EOF
Package: copperlit
Conflicts: upsolve-tracker
Replaces: upsolve-tracker
Version: ${version/-/\~}
Section: devel
Priority: optional
Architecture: amd64
Depends: libgtk-3-0, libwebkit2gtk-4.1-0
Maintainer: Saif-Sakib <https://github.com/Saif-Sakib>
Description: Daily planner, study tracker, and focus timer
EOF
cat > "$deb_dir/usr/share/applications/copperlit.desktop" <<'EOF'
[Desktop Entry]
Version=1.0
Type=Application
Name=Copperlit
Comment=Daily planner and focus timer
Exec=copperlit
Icon=copperlit
Terminal=false
Categories=Office;
Keywords=planner;study;focus;timer;codeforces;upsolve;
StartupWMClass=copperlit
EOF
desktop-file-validate "$deb_dir/usr/share/applications/copperlit.desktop"
install -D -m 0755 "$stage_dir/copperlit" "$deb_dir/usr/bin/copperlit"
install -D -m 0644 build/appicon.svg "$deb_dir/usr/share/icons/hicolor/scalable/apps/copperlit.svg"
install -D -m 0644 build/appicon.png "$deb_dir/usr/share/icons/hicolor/256x256/apps/copperlit.png"
metainfo="io.github.saif_sakib.copperlit.metainfo.xml"
install -D -m 0644 "build/$metainfo" "$deb_dir/usr/share/metainfo/$metainfo"
# Validate the standard filename here. appimagetool looks for copperlit.appdata.xml.
if command -v appstreamcli >/dev/null; then
  appstreamcli validate-tree --no-net "$deb_dir"
fi
deb_file="$out_dir/copperlit-linux-amd64.deb"
dpkg-deb --root-owner-group --build "$deb_dir" "$deb_file"
dpkg-deb --extract "$deb_file" "$stage_dir/deb-check"
"$stage_dir/deb-check/usr/bin/copperlit" --self-test

app_dir="$stage_dir/AppDir"
mkdir -p "$app_dir"
cp -a "$deb_dir/usr" "$app_dir/"
cp "$deb_dir/usr/share/applications/copperlit.desktop" "$app_dir/copperlit.desktop"
cp build/appicon.png "$app_dir/copperlit.png"
ln -s copperlit.png "$app_dir/.DirIcon"
cat > "$app_dir/AppRun" <<'EOF'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/usr/bin/copperlit" "$@"
EOF
chmod 0755 "$app_dir/AppRun"
appimagetool="$stage_dir/appimagetool"
curl -fsSL https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage -o "$appimagetool"
chmod 0755 "$appimagetool"
appimage="$out_dir/Copperlit-x86_64.AppImage"
ARCH=x86_64 "$appimagetool" --appimage-extract-and-run --no-appstream "$app_dir" "$appimage"
"$appimage" --appimage-extract-and-run --self-test
