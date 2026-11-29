# Build, test, and release

[Project overview](../README.md) · [Platform prerequisites](install.md)

## Project layout

| Path | Contents |
| --- | --- |
| `desktop/` | Wails entry point, Go backend, and native window integration |
| `desktop/internal/` | SQLite, timer, tracker, sync, and other desktop services |
| `desktop/frontend/` | Preact and TypeScript desktop interface |
| `desktop/build/` | App icons and the Linux packaging script |
| `docs/` | Mobile web app served by GitHub Pages |
| `desktop/internal/remote/pwa/` | Generated copy of the phone app embedded in the desktop |
| `tests/` | Mobile JavaScript regression tests |

Edit the mobile app in `docs/`. After edits, update the service worker cache version in `docs/sw.js` and run `make sync-pwa` from the repository root. Go embeds the generated copy and GitHub Pages serves the original.

## Local verification

Install the Linux dependencies from the installation guide, then run these commands from the repository root.

```sh
make test-cross
make build
./desktop/build/bin/copperlit --self-test
```

`make test` checks the desktop bundle, Go tests, the mobile assets, and mobile sync regressions. `make test-cross` also runs Go vet for Linux and both Windows architectures and builds both Windows executables. Linux release builds use Ubuntu 22.04 to keep the glibc baseline at 2.35.

For a separate frontend change, run `npm ci`, `npm run typecheck`, and `npm run build` in `desktop/frontend/`.

## Desktop releases

The [Desktop CI and Release workflow](../.github/workflows/release.yml) checks Linux, Windows, and Apple Silicon macOS. It uploads testable artifacts for branch and pull request builds. A version tag such as `v1.0.0` publishes the desktop downloads and their SHA256 checksums when the build matrix passes.

Linux packages are built by `bash desktop/build/package-linux.sh` after the frontend bundle is built. It produces a tarball, Debian package, and AppImage under `desktop/out/`. The staging files are temporary. Use the same Ubuntu 22.04 build dependencies as CI to reproduce the release artifacts.

GitHub Pages publishes `docs/` from the `main` branch.
