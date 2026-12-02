# AGENTS.md — Copperlit

The primary target is **`desktop/`** (Go 1.26+, Wails v2, SQLite, Preact, and Vite), paired with the **`docs/`** offline-first mobile PWA.

---

## Routing Map (Where to Look)

| Task | Files |
| :--- | :--- |
| App entry, CLI (`--version`/`--self-test`), Wails config | `desktop/main.go` |
| Wails shell, tray/HUD, dialogs, OS helpers | `desktop/app.go` |
| Tracker/CF/settings/import-export Wails APIs | `desktop/app_tracker.go` |
| Timer ticker, stopwatch/countdown, study topics/sessions | `desktop/app_timer.go` |
| Auto-sync and cloud sync Wails APIs | `desktop/app_sync.go` |
| Domain structs & constants (`AppVersion`, `TimerState`) | `desktop/internal/model/model.go` |
| SQLite open/WAL/migrations, meta & timer state | `desktop/internal/db/db.go` |
| SQLite settings persistence & clamps | `desktop/internal/db/settings.go` |
| SQLite problems CRUD & bulk status/deadline ops | `desktop/internal/db/problems.go` |
| SQLite topics, idempotent sessions, tombstones, sync apply | `desktop/internal/db/study.go` |
| Codeforces API, deadline planner, CF sync, stats | `desktop/internal/{codeforces,planner,sync,stats}/` |
| Secret GitHub Gist merge & API client | `desktop/internal/cloudsync/{merge.go,gist.go,service.go}` |
| Timer engine, OS tray, click-through glass pill, OS toast/audio, secrets, CSV/JSON I/O | `desktop/internal/{timer,tray,pill,notify,secrets,export}/` |
| GitHub Pages Mobile PWA | `docs/{index.html,app.css,sync.js,app.js,sw.js,manifest.webmanifest,icon.png}` |
| Desktop UI (Preact + TypeScript + Vite) | `desktop/frontend/src/{App.tsx,api.ts,types.ts,styles/app.css,views/,modals/,components/,hooks/,utils/}` |
| Android UI & Shell | `android/app/src/main/kotlin/com/copperlit/app/{MainActivity.kt,ui/tabs/,ui/widgets/,ui/common/,ui/FocusAmbientActivity.kt}` |
| Android Services, CF, Sync & DB | `android/app/src/main/kotlin/com/copperlit/app/{timer/,sync/,cf/,data/,model/}` |
| Build, install, Windows resources, CI releases | `Makefile`, `install.sh`, `install.ps1`, `scripts/`, `tests/`, `desktop/{build,winres}/`, `.github/workflows/` |
| Installation, Android, sync, and development guides | `guides/{README.md,install.md,android.md,sync-and-backup.md,google-drive-sync.md,development.md,play-store-release.md}` |

---

## Verification

Run `make test-cross` from the repository root for desktop and mobile checks. Run `make test-pwa` when working only on the phone app. Build and release commands are in the [development guide](guides/development.md).

**Mandatory Post-Update Build & Install Rules:**
- **Android updates**: Every time `android/` is updated, always run `make build-android-release` to build the release APK (`android/app/build/outputs/apk/release/app-release.apk`).
- **Desktop updates**: Every time `desktop/` is updated, always install the updated desktop app on this PC by running `make install` (`./install.sh --from-source`). If a local `copperlit` instance is running, stop it only with `pkill -x copperlit` (never `pkill -f`) or instruct the user to restart it.

---

## Critical Design Invariants (Do Not Break)

1. **Linux Tray (`tray.go`, `start_other.go`)**: Keep `systray.RunWithExternalLoop`; call `systray.SetOnTapped` inside `Start()` **before** `startPlatform()` (`ItemIsMenu=false`); never call `SetOnSecondaryTapped`; never update `mStatus` or mutate menu items every 1s while running on Linux/macOS (update only on transitions & `TrayOpenedCh`, skipping `trayCtrl.Update` when `!snap.Running`); gate `hideToTray()` on `trayCtrl.Available()`.
2. **Windows Tray & Toast (`start_windows.go`, `notify_windows.go`)**: Keep `systray.Run` and `go-toast/v2` inside dedicated `runtime.LockOSThread()` goroutines (`toast.Silent` preserves independent `SoundEnabled`); cap `tooltip <= 120` runes; coarsen Windows progress icon buckets.
3. **UI Zoom & Mini-HUD (`app.css`, `App.tsx`, `main.go`)**: Keep `html { font-size: 14px }` separate from `body, #app { font-size: 1rem }`, `.mini-shell` fixed-px (`332×186`), `DisablePinchZoom: true`, and `IsZoomControlEnabled: false`.
4. **Timer & Stats (`timer/engine.go`, `stats/stats.go`)**: Check `< 30s` save threshold before mutating timer state in `ConsumeTargetForSave`. Reconcile study hours via `max(p.TimeMinutes, problemSessionSum[p.Key])` + orphan/topic sessions without double-counting.
5. **Sync Safety (`sync/sync.go`)**: Preserve `Notes`, manual `Deadline`, and `TimeMinutes`. Before reverting `Solved` -> `Todo`, verify exact keys and sibling Div. 1/2 contests within `±2` contest IDs by name.
6. **App Icon and Mobile PWA**: Edit the launcher foreground and background under `android/app/src/main/res/` and run `make sync-app-icon` to regenerate the desktop and web icons. Bump `CACHE_NAME` in `docs/sw.js` when cached files change. Build and test targets verify the shared PNG with `make check-pwa`.
7. **Linux Release Compatibility (`release.yml`, `install.sh`, `Makefile`)**: Keep Linux CI on `ubuntu-22.04` (`glibc 2.35`) and auto-detect `webkit2gtk-4.1` / `4.0`.
8. **Git Hygiene & Process Stop**: Never commit `.clasp.json`, `.env`, `*.db`, `*.cred`, `desktop/rsrc_windows_*.syso`, `desktop/dist/`, or `desktop/build/bin/`. Stop local instances with `pkill -x copperlit` (never `pkill -f`).

---

## Response Convention

After completing any task, always end your final response with a concise, numbered **Action Required** section telling the user step-by-step what they need to do next (e.g., exact shell commands, settings to toggle, git push/GitHub Pages steps, or UI actions). If nothing is needed from the user, explicitly state `None` under **Action Required**.
