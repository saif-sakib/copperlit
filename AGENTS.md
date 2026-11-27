# AGENTS.md — Upsolve Tracker

Guidance for coding agents working in this repository.

## Repository Overview

This repository contains two editions of Codeforces Upsolve Tracker:

1. **Desktop App (`desktop/`, primary active target)** — Cross-platform native app (Linux & Windows, plus macOS) built with **Go 1.26+**, **Wails v2**, pure-Go SQLite (`modernc.org/sqlite`), **Preact + TypeScript + Vite**, and **System Tray watch** (`fyne.io/systray`).
2. **Google Sheets + Apps Script Edition (`src/`)** — Original spreadsheet edition. Keep `src/` untouched unless explicitly asked to modify it.

---

## Architecture Map

### Backend (`desktop/`)
- `desktop/main.go`: CLI flags (`--version`, `--self-test`), embeds `frontend/dist` and `build/appicon.png`, configures Wails `options.App`, `SingleInstanceLock`, `linux.Options`, and `windows.Options`.
- `desktop/app.go`: Bound Wails methods, authoritative timer ticker loop (`timerLoop`), transition-only `minimizeWatcher`, `HideToTray`/`ShowFromTray`, floating mini-HUD (`EnterMiniMode`/`ExitMiniMode`), background auto-sync, native file dialogs, and OS data folder opener.
- `desktop/internal/model/`: Domain structs (`Problem`, `StudyTopic`, `StudySession`, `Settings`, `TimerState`, `TimerSnapshot`, `TimerSaveResult`, `SyncResult`, `DashboardStats`, etc.) and constants (`AppVersion`, `TimerKindProblem`, `TimerKindTopic`).
- `desktop/internal/db/`: SQLite WAL store (`ResolveDataDir`: `~/.local/share/upsolve-tracker` on Linux, `%APPDATA%\upsolve-tracker` on Windows, `~/Library/Application Support/upsolve-tracker` on macOS), idempotent `ALTER TABLE` schema migrations (`minimize_to_tray`, `ui_zoom`, `goal_study_min`, `tray_click_action`, `remote_enabled`, `remote_port`, `cloud_sync_enabled`, `cloud_gist_id`, `cloud_pwa_url`, `study_sessions.client_id`), `sync_tombstones`, `study_topics` (with one-time starter seeding) and idempotent `study_sessions` (`InsertStudySessionIfAbsent`, `DeleteStudySessionByClientID`, `ApplyMergedSyncState`), `BulkMarkSolved`, `BulkRevertToTodo`.
- `desktop/internal/codeforces/`: Retrying Codeforces API client (`contest.list`, `problemset.problems`, paginated `user.status`), include/exclude contest matcher, problem URL/shorthand parser.
- `desktop/internal/vjudge/`: Optional Vjudge session login and submission scraper (Codeforces problems only; non-fatal during sync).
- `desktop/internal/secrets/`: OS keyring (`zalando/go-keyring`) with `0600` local fallbacks (`vj.cred` for Vjudge, `gh.cred` for GitHub PAT).
- `desktop/internal/cloudsync/`: Two-way Private GitHub Gist sync (`merge.go`, `gist.go`, `service.go`, `cloudsync_test.go`) with RFC3339 timezone-aware merge, `client_id` deduplication, legacy-time base reconciliation, 180-day tombstone pruning, and HTTPS PWA pairing QR generator.
- `desktop/internal/planner/`: Deterministic deadline planner (`new_only` vs `replan_all`, `newest`/`hard`/`easy`/`random` with FNV-1a + Murmur3 finalizer shuffle) and priority sorting.
- `desktop/internal/sync/`: Mutex-locked two-way sync across Codeforces + Vjudge (inserts unsolved/tried problems, refreshes placeholders, reconciles `Solved` ↔ `Todo` using exact keys + sibling Div. 1/2 contests within `±2` contest IDs by name, plans deadlines while preserving notes/manual deadlines/minutes).
- `desktop/internal/stats/`: Daily study hours & CF solve streaks with grace-day logic, today/week topic breakdowns, backlog clear estimate, rating bands, 14-day stacked hours/solves bar & 12-week heatmap data (reconciling legacy `problems.time_minutes` without double-counting against `study_sessions`).
- `desktop/internal/timer/`: Thread-safe universal stopwatch/countdown engine supporting both CF problems and custom study topics (`SelectTarget`, `ConsumeTargetForSave`), single-fire overtime check, safe `ConsumeForSave(now, allowZero)`.
- `desktop/internal/tray/`:
  - `tray.go`: Diff-cached tray icon/tooltip/menu controller, `TrayOpenedCh` menu header refresh, `SetOnTapped` registered in `Start()` **before** `startPlatform()` so Linux exports `ItemIsMenu=false` (separating left-click from right-click menu), tooltip truncated to `<= 120` runes for Windows `NOTIFYICONDATAW`.
  - `start_other.go` (`!windows`): Uses `systray.RunWithExternalLoop` (required on Linux).
  - `start_windows.go` (`windows`): Runs `systray.Run` in a dedicated `runtime.LockOSThread()` goroutine so Win32 window creation and `GetMessage` share the same OS thread.
  - `available_linux.go` / `available_other.go`: Verifies D-Bus `StatusNotifierWatcher` on Linux before hiding window to tray.
  - `icon.go`: Pure-Go 48×48 4×4-supersampled Pomodorolm gradient ring icon (PNG on Linux/macOS, 22-byte ICO-wrapped PNG on Windows).
- `desktop/internal/remote/`: Opt-in LAN/Tailscale HTTP API + offline-capable PWA (`mobile.html`, `sw.js`, idempotent `POST /api/sync/push`), platform firewall diagnostics (`firewall_linux.go`, `firewall_windows.go`, `firewall_other.go`), QR code pairing via `github.com/skip2/go-qrcode`, constant-time `X-Upsolve-Token` / `?token=` auth.
- `docs/`: Static HTTPS Offline-First Mobile PWA (`index.html`, `sw.js`, `manifest.webmanifest`, `icon.png`, `.nojekyll`) for GitHub Pages (`/docs` folder); keep `docs/index.html` and `docs/sw.js` identical to `desktop/internal/remote/mobile.html` and `sw.js` via `make sync-pwa`.
- `desktop/internal/notify/`:
  - `notify.go` + `notify_unix.go` (`!windows`): `notify-send` / `canberra-gtk-play` / `paplay` on Linux, `osascript` / `afplay` on macOS.
  - `notify_windows.go` (`windows`): `go-toast/v2` in a `runtime.LockOSThread()` MTA goroutine (`toast.Silent`) + Win32 `PlaySoundW` (`SystemNotification`) with `MessageBeep` fallback.
- `desktop/internal/export/`: JSON backup export/import, CSV export, Google Sheets CSV importer.

### Frontend (`desktop/frontend/src/`)
- `App.tsx`, `api.ts`, `types.ts`, `utils/format.ts`, `styles/app.css`
- `components/`: `TrackerView.tsx`, `DashboardView.tsx`, `TimerView.tsx`, `MiniTimer.tsx`, `SettingsView.tsx`, `ProblemDrawer.tsx`, `AddProblemModal.tsx`, `LogStudyModal.tsx`, `PhoneRemoteModal.tsx`, `VjudgeModal.tsx`, `CommandPalette.tsx`, `Toast.tsx`

### Packaging & Releases
- `desktop/build/`: `appicon.svg`, `appicon.png` (256×256)
- `desktop/winres/winres.json`: Icon, `PerMonitorV2` DPI manifest, and PE version metadata generated by `github.com/tc-hib/go-winres@v0.3.3`
- `install.sh` (Linux) & `install.ps1` (Windows, compatible with Windows PowerShell 5.1 `irm ... | iex` and PowerShell 7)
- `Makefile` & `.github/workflows/release.yml` (Linux on `ubuntu-22.04` for `glibc 2.35` `.tar.gz`/`.deb`/`.AppImage`, Windows x64/ARM64 `.exe`/`.zip`, macOS ARM64 `.tar.gz`)

---

## Common Commands

### Frontend Typecheck & Build
```bash
cd desktop/frontend && npx tsc --noEmit && npm run build
```

### Go Vet & Unit Tests
```bash
cd desktop && go vet ./... && go test -count=1 -v ./internal/...
```

### Windows Cross-Vet & Cross-Build (from Linux/macOS)
```bash
make test-cross
# Or build .exe binaries into desktop/dist/ (cleans temporary *.syso automatically):
make build-windows
```

### Local Linux Install & Smoke Verification
```bash
./install.sh --from-source
upsolve-tracker --version
upsolve-tracker --self-test
desktop-file-validate "$HOME/.local/share/applications/upsolve-tracker.desktop"
```

### Script & Workflow Syntax Checks
```bash
bash -n install.sh
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/release.yml'))"
```

---

## Critical Design Invariants (Do Not Break)

1. **Linux System Tray (`tray.go` & `start_other.go`)**:
   - Keep `systray.RunWithExternalLoop` on Linux (`fyne.io/systray` `Register()` is a no-op stub on Linux).
   - Register `systray.SetOnTapped` inside `Start()` **before** `startPlatform()` (so D-Bus exports `ItemIsMenu=false` and separates left-click from right-click menu), and never call `systray.SetOnSecondaryTapped`.
   - Never mutate clickable menu items or update `mStatus` on every 1s tick while running on Linux/macOS; DBusMenu `LayoutUpdated` signals swallow clicks. Update `mStatus` only on state transitions and `systray.TrayOpenedCh` (`app.go` skips `trayCtrl.Update` when `!snap.Running`).
   - Always gate `hideToTray()` on `trayCtrl.Available()` so environments without a tray host (e.g., stock GNOME without AppIndicator) never lose the window.

2. **Windows System Tray & Notifications (`start_windows.go`, `notify_windows.go`)**:
   - Keep `systray.Run` inside a dedicated `runtime.LockOSThread()` goroutine on Windows so Win32 window creation and message pumping run on the same thread.
   - Keep `tooltip` capped at `<= 120` runes (`NOTIFYICONDATAW.szTip` limit is 127 UTF-16 units) and coarsen Windows icon progress buckets to limit `%TEMP%` icon files and `HICON` handles.
   - Keep `go-toast/v2` inside a `LockOSThread()` goroutine (MTA `RoInitialize(1)` isolated from Wails's STA thread) with `Audio: toast.Silent` so `SoundEnabled` remains independent.

3. **UI Zoom & Layout (`app.css`, `App.tsx`, `main.go`)**:
   - Keep `html { font-size: 14px }` separate from `body, #app { font-size: 1rem }` and drive zoom via `document.documentElement.style.fontSize`. Keep `.mini-shell` fixed-pixel so UI zoom does not break the `332×186` floating HUD.
   - Keep `DisablePinchZoom: true` and `IsZoomControlEnabled: false` in `windows.Options` so Edge WebView2 does not fight in-app `rem` zoom.

4. **Timer & Study-Hours Accuracy (`timer/engine.go`, `stats/stats.go`)**:
   - Backend owns timing state (`TimerEngine` + SQLite `timer_state`) for both `problem` and `topic` targets. In `ConsumeTargetForSave`, validate minimum threshold (`< 30s` when not marking solved) *before* resetting/mutating state so failed saves keep elapsed time intact.
   - In `stats.Compute`, reconcile legacy `problems.time_minutes` with `study_sessions` via `max(p.TimeMinutes, problemSessionSum[p.Key])` + orphan problem sessions + topic sessions so existing logged problem time is never double-counted.

5. **Two-Way Sync Safety (`sync/sync.go`)**:
   - Preserve user `Notes`, manual `Deadline`, and `TimeMinutes` on existing rows during sync.
   - When reverting `Solved` → `Todo`, check exact keys, sibling Div. 1/2 contests within `±2` contest IDs by problem name, and Vjudge CF status so legitimate contest-cross solves are not wrongly reverted.

6. **Cross-Platform Linux Compatibility (`release.yml`, `install.sh`, `Makefile`)**:
   - Keep Linux CI releases on `ubuntu-22.04` (`glibc 2.35`) rather than newer runners so binaries work across Ubuntu 22.04+, Debian 12+, Arch/Manjaro, Fedora 38+, Mint, and Pop!\_OS.
   - Keep `webkit2gtk-4.1` with automatic `webkit2gtk-4.0` detection in `install.sh` and `Makefile` source builds.

7. **Git Hygiene & Safe Process Stopping**:
   - Never commit `.clasp.json`, `.env`, `*.db`, `*.cred`, `desktop/rsrc_windows_*.syso`, `desktop/dist/`, or `desktop/build/bin/`.
   - When restarting/stopping local test instances on Linux, always use `pkill -x upsolve-tracker` (never `pkill -f ...upsolve-tracker...`, which can kill the caller shell).

---

## Response Convention

After completing any task, always end your final response with a concise, numbered **Action Required** section telling the user step-by-step what they need to do next (e.g., exact shell commands, settings to toggle, git push/GitHub Pages steps, or UI actions). If nothing is needed from the user, explicitly state `None` under **Action Required**.
