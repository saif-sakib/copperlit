# Build, test, and release

[Overview](../README.md) · [All Guides](README.md) · [Desktop Install](install.md) · [Android Setup](android.md)

## Project layout

| Path | Contents |
| --- | --- |
| `desktop/` | Wails entry point, Go backend, and native window integration |
| `desktop/internal/` | SQLite, timer, tracker, sync, and other desktop services |
| `desktop/frontend/src/` | Preact + TypeScript desktop UI (`views/`, `modals/`, `components/`, `hooks/`, `utils/`) |
| `desktop/build/` | App icons and the Linux packaging script |
| `android/` | Native Android app (`ui/tabs/`, `ui/widgets/`, `ui/common/`, `timer/`, `sync/`, `cf/`, `data/`) |
| `docs/` | Mobile web app served by GitHub Pages |
| `guides/` | Installation, sync, Android release, and development guides |
| `scripts/` | Asset build and icon generation scripts (`render-app-icon.py`) |
| `tests/` | Mobile JavaScript regression tests |

Edit the mobile web app in `docs/` and update the service worker cache version in `docs/sw.js` when cached files change. The Android launcher artwork in `android/app/src/main/res/` is the source for the desktop and web icons. Run `make sync-app-icon` with Python 3 and `rsvg-convert` to regenerate those assets.

## Local verification

Install the Linux dependencies from the installation guide, then run these commands from the repository root.

```sh
make test-cross
make build
./desktop/build/bin/copperlit --self-test
```

`make test` checks the desktop bundle, Go tests, the mobile assets, and mobile sync regressions. `make test-cross` also runs Go vet for Linux and both Windows architectures and builds both Windows executables. Linux release builds use Ubuntu 22.04 to keep the glibc baseline at 2.35.

For a separate frontend change, run `npm ci`, `npm run typecheck`, and `npm run build` in `desktop/frontend/`.

## Android verification

Install Android SDK Platform 36 and use Java 21. Run `make test-android` for unit tests or `make build-android-release` for a locally installable APK. The [Android CI workflow](../.github/workflows/android.yml) runs unit tests, release lint, and bundle packaging for changes in `android/`. Use the [Google Play release guide](play-store-release.md) to build with your upload key.

## Releases

The [CI and Release workflow](../.github/workflows/release.yml) builds Linux, Windows, and the Android APK (`copperlit-android.apk`) on branch pushes and pull requests and uploads their artifacts. Apple Silicon macOS (`copperlit-darwin-arm64.tar.gz`) builds on `v*` release tags and manual `workflow_dispatch` runs (defaulting to `macos-15`, with `include_macos` and `macos_runner` dispatch inputs). A version tag such as `v1.0.0` publishes the built desktop archives, `copperlit-android.apk`, and `SHA256SUMS.txt` once builds pass.

Linux packages are built by `bash desktop/build/package-linux.sh` after the frontend bundle is built. It produces a tarball, Debian package, and AppImage under `desktop/out/`. The staging files are temporary. Use the same Ubuntu 22.04 build dependencies as CI to reproduce the release artifacts.

GitHub Pages publishes `docs/` from the `main` branch.
