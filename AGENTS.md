# AGENTS.md — Upsolve Tracker

Token-efficient guide for coding agents. Primary target is **`desktop/`** (Go 1.26+, Wails v2, `modernc.org/sqlite`, Preact + TS + Vite, `fyne.io/systray`) paired with the **`docs/`** offline-first mobile PWA.

---

## Routing Map (Where to Look)

| Task | Files |
| :--- | :--- |
| App entry, CLI (`--version`/`--self-test`), Wails config | `desktop/main.go` |
| Wails shell, tray/HUD, dialogs, OS helpers | `desktop/app.go` |
| Tracker/CF/Vjudge/settings/import-export Wails APIs | `desktop/app_tracker.go` |
| Timer ticker, stopwatch/countdown, study topics/sessions | `desktop/app_timer.go` |
| Auto-sync, Gist Cloud Sync & LAN Remote Wails APIs | `desktop/app_sync.go` |
| Domain structs & constants (`AppVersion`, `TimerState`) | `desktop/internal/model/model.go` |
| SQLite open/WAL/migrations, meta & timer state | `desktop/internal/db/db.go` |
| SQLite settings persistence & clamps | `desktop/internal/db/settings.go` |
| SQLite problems CRUD & bulk status/deadline ops | `desktop/internal/db/problems.go` |
| SQLite topics, idempotent sessions, tombstones, sync apply | `desktop/internal/db/study.go` |
| Codeforces API, Vjudge scraper, deadline planner, CF sync, stats | `desktop/internal/{codeforces,vjudge,planner,sync,stats}/` |
| Two-way Private GitHub Gist merge & API client | `desktop/internal/cloudsync/{merge.go,gist.go,service.go}` |
| Timer engine, OS tray, OS toast/audio, secrets, CSV/JSON I/O | `desktop/internal/{timer,tray,notify,secrets,export}/` |
| LAN HTTP remote, firewall checks, embedded PWA mirror | `desktop/internal/remote/{server.go,firewall_*.go,pwa/}` |
| GitHub Pages Mobile PWA (**canonical source** -> `make sync-pwa`) | `docs/{index.html,app.css,sync.js,app.js,sw.js,manifest.webmanifest,icon.png}` |
| Desktop UI (Preact + TypeScript + Vite) | `desktop/frontend/src/{App.tsx,api.ts,types.ts,styles/app.css,components/}` |
| Build, install, Windows resources, CI releases | `Makefile`, `install.sh`, `install.ps1`, `desktop/{build,winres}/`, `.github/workflows/release.yml` |
| Google Sheets + Apps Script edition (archived) | `legacy/google-sheets/` (**leave untouched** unless explicitly asked) |

---

## Verification Commands

```bash
# 1. Frontend typecheck & production bundle
cd desktop/frontend && npx tsc --noEmit && npm run build

# 2. PWA sync parity, JS checks & Go tests (Linux + Windows cross-vet)
make check-pwa
cd desktop && go vet ./... && go test -count=1 ./internal/...
make test-cross

# 3. Windows .exe cross-build (auto-cleans temporary *.syso)
make build-windows

# 4. Local Linux install & smoke test
(pkill -x upsolve-tracker || true) && ./install.sh --from-source
upsolve-tracker --version && upsolve-tracker --self-test
desktop-file-validate "$HOME/.local/share/applications/upsolve-tracker.desktop"

# 5. Installer & workflow syntax
bash -n install.sh
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/release.yml'))"
```

---

## Critical Design Invariants (Do Not Break)

1. **Linux Tray (`tray.go`, `start_other.go`)**: Keep `systray.RunWithExternalLoop`; call `systray.SetOnTapped` inside `Start()` **before** `startPlatform()` (`ItemIsMenu=false`); never call `SetOnSecondaryTapped`; never update `mStatus` or mutate menu items every 1s while running on Linux/macOS (update only on transitions & `TrayOpenedCh`, skipping `trayCtrl.Update` when `!snap.Running`); gate `hideToTray()` on `trayCtrl.Available()`.
2. **Windows Tray & Toast (`start_windows.go`, `notify_windows.go`)**: Keep `systray.Run` and `go-toast/v2` inside dedicated `runtime.LockOSThread()` goroutines (`toast.Silent` preserves independent `SoundEnabled`); cap `tooltip <= 120` runes; coarsen Windows progress icon buckets.
3. **UI Zoom & Mini-HUD (`app.css`, `App.tsx`, `main.go`)**: Keep `html { font-size: 14px }` separate from `body, #app { font-size: 1rem }`, `.mini-shell` fixed-px (`332×186`), `DisablePinchZoom: true`, and `IsZoomControlEnabled: false`.
4. **Timer & Stats (`timer/engine.go`, `stats/stats.go`)**: Check `< 30s` save threshold before mutating timer state in `ConsumeTargetForSave`. Reconcile study hours via `max(p.TimeMinutes, problemSessionSum[p.Key])` + orphan/topic sessions without double-counting.
5. **Sync Safety (`sync/sync.go`)**: Preserve `Notes`, manual `Deadline`, and `TimeMinutes`. Before reverting `Solved` -> `Todo`, verify exact keys, sibling Div. 1/2 contests within `±2` contest IDs by name, and Vjudge CF status.
6. **PWA Mirror (`docs/` -> `desktop/internal/remote/pwa/`)**: Always edit `docs/`, bump `CACHE_NAME` in `docs/sw.js` if cached shell filenames/assets change, and run `make sync-pwa` so `make check-pwa` passes (GitHub Actions runs `go test` without `make`).
7. **Linux Release Compatibility (`release.yml`, `install.sh`, `Makefile`)**: Keep Linux CI on `ubuntu-22.04` (`glibc 2.35`) and auto-detect `webkit2gtk-4.1` / `4.0`.
8. **Git Hygiene & Process Stop**: Never commit `.clasp.json`, `.env`, `*.db`, `*.cred`, `desktop/rsrc_windows_*.syso`, `desktop/dist/`, or `desktop/build/bin/`. Stop local instances with `pkill -x upsolve-tracker` (never `pkill -f`).

---

## Response Convention

After completing any task, always end your final response with a concise, numbered **Action Required** section telling the user step-by-step what they need to do next (e.g., exact shell commands, settings to toggle, git push/GitHub Pages steps, or UI actions). If nothing is needed from the user, explicitly state `None` under **Action Required**.
