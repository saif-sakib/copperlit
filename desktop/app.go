package main

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/cloudsync"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/codeforces"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/notify"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/remote"
	syncsvc "github.com/Saif-Sakib/upsolve_tracker/desktop/internal/sync"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/timer"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/tray"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/vjudge"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx              context.Context
	store            *db.Store
	cf               *codeforces.Client
	vj               *vjudge.Client
	syncer           *syncsvc.Service
	timerEngine      *timer.Engine
	timerMu          sync.Mutex
	timerWake        chan struct{}
	trayCtrl         *tray.Controller
	remoteSrv        *remote.Server
	remoteConfigMu   sync.Mutex
	cloudSync        *cloudsync.Service
	cloudDebounceMu  sync.Mutex
	cloudDebounceTmr *time.Timer
	miniMu           sync.Mutex
	isMini           bool
	savedW           int
	savedH           int
	winMu            sync.Mutex
	windowHidden     bool
	quitting         bool
	showGraceUntil   time.Time
	minimizeToTray   atomic.Bool
	dataRevision     atomic.Uint64
	cfSyncInFlight   atomic.Bool
	remoteEpoch      string
	stopAuto         chan struct{}
	stopOnce         sync.Once
	quitOnce         sync.Once
}

func NewApp(store *db.Store, appIconPNG []byte) *App {
	cf := codeforces.NewClient()
	vj := vjudge.NewClient()
	eng := timer.NewEngine()

	app := &App{
		store:       store,
		cf:          cf,
		vj:          vj,
		syncer:      syncsvc.NewService(store, cf, vj),
		timerEngine: eng,
		timerWake:   make(chan struct{}, 1),
		cloudSync:   cloudsync.NewService(store, store.DataDir()),
		savedW:      1180,
		savedH:      720,
		stopAuto:    make(chan struct{}),
		remoteEpoch: time.Now().UTC().Format(time.RFC3339Nano),
	}

	app.restoreInitialTimer()
	app.remoteSrv = remote.NewServer(app, appIconPNG)

	app.trayCtrl = tray.NewController(tray.Callbacks{
		OnLeftClick:   app.onTrayLeftClick,
		OnToggleShow:  app.ToggleWindowVisibility,
		OnToggleFloat: app.ToggleFloatFromTray,
		OnToggleTimer: func() { _, _ = app.TimerToggle() },
		OnSaveTime:    func() { _, _ = app.TimerSaveCurrent(false) },
		OnSaveSolved:  func() { _, _ = app.TimerSaveCurrent(true) },
		OnResetTimer:  func() { _ = app.TimerReset() },
		OnSyncNow:     func() { go app.runBackgroundSync() },
		OnQuit:        app.QuitApp,
	})

	return app
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.trayCtrl.Start()
	a.refreshTray(false)
	if cfg, err := a.store.GetSettings(); err == nil {
		a.minimizeToTray.Store(cfg.MinimizeToTray)
		if cfg.RemoteEnabled {
			_ = a.applyRemoteSettings(cfg)
		}
	}
	go a.timerLoop()
	go a.minimizeWatcher()
	go a.cloudPollLoop()
	go a.autoSyncLoop()
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(sigCh)
		select {
		case <-sigCh:
			a.QuitApp()
		case <-a.stopAuto:
		}
	}()
	go func() {
		select {
		case <-time.After(4 * time.Second):
			if !a.trayCtrl.Available() && a.ctx != nil {
				runtime.EventsEmit(a.ctx, "tray:unavailable", true)
			}
		case <-a.stopAuto:
		}
	}()
}

func (a *App) onSecondInstanceLaunch(_ options.SecondInstanceData) {
	a.ShowFromTray()
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.isQuitting() {
		return false
	}
	cfg, err := a.store.GetSettings()
	if err == nil && cfg.MinimizeToTray && a.hideToTray() {
		return true
	}
	return false
}

func (a *App) stopCloudDebounce() {
	a.cloudDebounceMu.Lock()
	if a.cloudDebounceTmr != nil {
		a.cloudDebounceTmr.Stop()
		a.cloudDebounceTmr = nil
	}
	a.cloudDebounceMu.Unlock()
}

func (a *App) shutdown(ctx context.Context) {
	a.stopOnce.Do(func() { close(a.stopAuto) })
	a.flushPendingCloudSync()
	a.stopCloudDebounce()
	if a.remoteSrv != nil {
		a.remoteSrv.Stop()
	}
	a.trayCtrl.Stop()
	_ = a.store.Close()
}

func (a *App) isWindowHidden() bool {
	a.winMu.Lock()
	defer a.winMu.Unlock()
	return a.windowHidden
}

func (a *App) isQuitting() bool {
	a.winMu.Lock()
	defer a.winMu.Unlock()
	return a.quitting
}

func (a *App) hideToTray() bool {
	if a.ctx == nil || !a.trayCtrl.Available() {
		return false
	}
	a.winMu.Lock()
	if a.windowHidden {
		a.winMu.Unlock()
		return true
	}
	a.windowHidden = true
	a.winMu.Unlock()

	runtime.WindowHide(a.ctx)
	a.refreshTray(false)
	return true
}

func (a *App) HideToTray() bool {
	if a.hideToTray() {
		return true
	}
	if a.ctx != nil {
		runtime.WindowMinimise(a.ctx)
	}
	return false
}

func (a *App) ShowFromTray() {
	if a.ctx == nil {
		return
	}
	a.winMu.Lock()
	a.windowHidden = false
	a.showGraceUntil = time.Now().Add(1500 * time.Millisecond)
	a.winMu.Unlock()

	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
	a.refreshTray(false)
}

func (a *App) onTrayLeftClick() {
	cfg, err := a.store.GetSettings()
	if err == nil && cfg.TrayClickAction == model.TrayClickToggleTimer {
		_, _ = a.TimerToggle()
		return
	}
	a.ToggleWindowVisibility()
}

func (a *App) ToggleWindowVisibility() {
	if a.isWindowHidden() || (a.ctx != nil && runtime.WindowIsMinimised(a.ctx)) {
		a.ShowFromTray()
	} else {
		a.hideToTray()
	}
}

func (a *App) ToggleFloatFromTray() {
	a.ShowFromTray()
	a.miniMu.Lock()
	currentlyMini := a.isMini
	a.miniMu.Unlock()

	if currentlyMini {
		a.ExitMiniMode()
	} else {
		a.EnterMiniMode()
	}
}

func (a *App) QuitApp() {
	a.quitOnce.Do(func() {
		a.winMu.Lock()
		a.quitting = true
		a.winMu.Unlock()

		a.flushPendingCloudSync()
		a.stopOnce.Do(func() { close(a.stopAuto) })
		a.stopCloudDebounce()
		if a.remoteSrv != nil {
			a.remoteSrv.Stop()
		}
		a.trayCtrl.Stop()
		if a.ctx != nil {
			runtime.Quit(a.ctx)
		}
	})
}

func (a *App) minimizeWatcher() {
	ticker := time.NewTicker(350 * time.Millisecond)
	defer ticker.Stop()

	wasMinimized := false
	for {
		select {
		case <-a.stopAuto:
			return
		case <-ticker.C:
			if a.ctx == nil || a.isQuitting() || a.isWindowHidden() {
				wasMinimized = false
				continue
			}
			a.winMu.Lock()
			inGrace := time.Now().Before(a.showGraceUntil)
			a.winMu.Unlock()
			if inGrace {
				wasMinimized = false
				continue
			}
			if !a.minimizeToTray.Load() {
				wasMinimized = false
				continue
			}
			min := runtime.WindowIsMinimised(a.ctx)
			if min && !wasMinimized {
				a.hideToTray()
			}
			wasMinimized = min
		}
	}
}

func (a *App) refreshTray(pulse bool) {
	snap := a.timerEngine.Snapshot(a.syncedNow())
	a.trayCtrl.Update(snap, !a.isWindowHidden(), pulse)
}

func (a *App) emitTimerSnapshot() model.TimerSnapshot {
	snap := a.timerEngine.Snapshot(a.syncedNow())
	a.trayCtrl.Update(snap, !a.isWindowHidden(), false)
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "timer:state", snap)
	}
	select {
	case a.timerWake <- struct{}{}:
	default:
	}
	return snap
}

func (a *App) emitDataRefresh() {
	revision := a.dataRevision.Add(1)
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "data:refresh", revision)
	}
}

func (a *App) EnterMiniMode() {
	a.ShowFromTray()
	a.miniMu.Lock()
	defer a.miniMu.Unlock()
	if a.isMini || a.ctx == nil {
		return
	}
	w, h := runtime.WindowGetSize(a.ctx)
	if w > 400 && h > 300 {
		a.savedW, a.savedH = w, h
	}
	a.isMini = true
	runtime.WindowUnmaximise(a.ctx)
	runtime.WindowSetMinSize(a.ctx, 300, 168)
	runtime.WindowSetSize(a.ctx, 332, 186)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.EventsEmit(a.ctx, "mini:mode", true)
}

func (a *App) ExitMiniMode() {
	a.miniMu.Lock()
	defer a.miniMu.Unlock()
	if !a.isMini || a.ctx == nil {
		return
	}
	a.isMini = false
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
	runtime.WindowSetMinSize(a.ctx, 680, 480)
	w, h := a.savedW, a.savedH
	if w < 680 {
		w = 1180
	}
	if h < 480 {
		h = 720
	}
	runtime.WindowSetSize(a.ctx, w, h)
	runtime.EventsEmit(a.ctx, "mini:mode", false)
}

func (a *App) OpenExternalURL(url string) {
	if a.ctx != nil && strings.HasPrefix(url, "https://") {
		runtime.BrowserOpenURL(a.ctx, url)
	}
}

func (a *App) SendNotification(title, body string) {
	cfg, err := a.store.GetSettings()
	if err == nil && !cfg.NotificationsEnabled {
		return
	}
	notify.Send(title, body)
}

func (a *App) OpenDataFolder() error {
	dir := a.store.DataDir()
	switch goruntime.GOOS {
	case "linux":
		return exec.Command("xdg-open", dir).Start()
	case "darwin":
		return exec.Command("open", dir).Start()
	case "windows":
		return exec.Command("explorer", filepath.Clean(dir)).Start()
	default:
		return nil
	}
}
