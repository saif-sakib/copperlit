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
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/pill"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/remote"
	syncsvc "github.com/Saif-Sakib/upsolve_tracker/desktop/internal/sync"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/timer"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/tray"
	"github.com/wailsapp/wails/v2/pkg/options"
)

type App struct {
	window           appWindow
	store            *db.Store
	cf               *codeforces.Client
	syncer           *syncsvc.Service
	timerEngine      *timer.Engine
	timerMu          sync.Mutex
	timerWake        chan struct{}
	trayCtrl         *tray.Controller
	pillCtrl         *pill.Controller
	remoteSrv        *remote.Server
	remoteConfigMu   sync.Mutex
	cloudSync        *cloudsync.Service
	cloudDebounceMu  sync.Mutex
	cloudDebounceTmr *time.Timer
	miniMu           sync.Mutex
	isMini           bool
	winMu            sync.Mutex
	windowHidden     bool
	quitting         bool
	showGraceUntil   time.Time
	windowWake       chan struct{}
	minimizeToTray   atomic.Bool
	dataRevision     atomic.Uint64
	routineRevision  atomic.Uint64
	cfSyncInFlight   atomic.Bool
	remoteEpoch      string
	stopAuto         chan struct{}
	stopOnce         sync.Once
	quitOnce         sync.Once
}

func NewApp(store *db.Store, appIconPNG []byte) *App {
	cf := codeforces.NewClient()
	eng := timer.NewEngine()

	app := &App{
		store:       store,
		cf:          cf,
		syncer:      syncsvc.NewService(store, cf),
		timerEngine: eng,
		timerWake:   make(chan struct{}, 1),
		windowWake:  make(chan struct{}, 1),
		cloudSync:   cloudsync.NewService(store, store.DataDir()),
		pillCtrl:    pill.NewController(),
		stopAuto:    make(chan struct{}),
		remoteEpoch: time.Now().UTC().Format(time.RFC3339Nano),
	}

	app.restoreInitialTimer()
	app.remoteSrv = remote.NewServer(app, appIconPNG)

	app.trayCtrl = tray.NewController(tray.Callbacks{
		OnLeftClick:   app.onTrayLeftClick,
		OnToggleShow:  app.ToggleWindowVisibility,
		OnTogglePill:  func() { _, _ = app.ToggleGlassPill() },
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
	a.window = &wailsWindow{ctx: ctx, placement: WindowPlacement{Width: 1180, Height: 720}}
	a.startCore()
}

func (a *App) applyWindow(command WindowCommand) (WindowResult, error) {
	if a.window == nil {
		return WindowResult{}, os.ErrClosed
	}
	return a.window.apply(command)
}

func (a *App) emitUI(name string, args ...any) {
	if a.window != nil {
		a.window.emit(name, args...)
	}
}

func (a *App) listenActivation(activate <-chan struct{}) {
	for {
		select {
		case <-a.stopAuto:
			return
		case <-activate:
			a.ShowFromTray()
		}
	}
}

func (a *App) startCore() {
	a.trayCtrl.Start()
	if cfg, err := a.store.GetSettings(); err == nil {
		a.setMinimizeToTray(cfg.MinimizeToTray)
		a.applyGlassPillSettings(cfg)
		if cfg.RemoteEnabled {
			_ = a.applyRemoteSettings(cfg)
		}
	}
	if a.pillCtrl != nil {
		a.pillCtrl.Start()
	}
	a.refreshTray(false)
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
			if !a.trayCtrl.Available() {
				a.emitUI("tray:unavailable", true)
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
	if a.pillCtrl != nil {
		a.pillCtrl.Stop()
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
	if a.window == nil || !a.trayCtrl.Available() {
		return false
	}
	a.winMu.Lock()
	if a.windowHidden {
		a.winMu.Unlock()
		return true
	}
	a.windowHidden = true
	_, _ = a.applyWindow(WindowCommand{Kind: windowHide})
	a.winMu.Unlock()
	a.wakeWindowWatcher()
	a.refreshTray(false)
	return true
}

func (a *App) HideToTray() bool {
	if a.hideToTray() {
		return true
	}
	_, _ = a.applyWindow(WindowCommand{Kind: windowMinimize})
	return false
}

func (a *App) showWindow(mini bool) {
	if a.window == nil {
		return
	}
	a.winMu.Lock()
	if a.quitting {
		a.winMu.Unlock()
		return
	}
	a.miniMu.Lock()
	a.isMini = mini
	a.miniMu.Unlock()

	a.windowHidden = false
	a.showGraceUntil = time.Now().Add(1500 * time.Millisecond)
	_, err := a.applyWindow(WindowCommand{Kind: windowShow, Mini: mini})
	if err != nil {
		a.windowHidden = true
	}
	a.winMu.Unlock()
	if err != nil {
		notify.Send("Copperlit", "Could not open the planner window.")
	}
	a.wakeWindowWatcher()
	a.refreshTray(false)
}

func (a *App) ShowFromTray() {
	a.showWindow(false)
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
	state, _ := a.applyWindow(WindowCommand{Kind: windowIsMinimized})
	if a.isWindowHidden() || state.Minimized {
		a.ShowFromTray()
	} else {
		a.hideToTray()
	}
}

func (a *App) ToggleFloatFromTray() {
	hidden := a.isWindowHidden()
	state, _ := a.applyWindow(WindowCommand{Kind: windowIsMinimized})
	a.miniMu.Lock()
	currentlyMini := a.isMini
	a.miniMu.Unlock()

	if !hidden && !state.Minimized && currentlyMini {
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
		if a.pillCtrl != nil {
			a.pillCtrl.Stop()
		}
		a.trayCtrl.Stop()
		_, _ = a.applyWindow(WindowCommand{Kind: windowQuit})
	})
}

func (a *App) minimizeWatcher() {
	ticker := time.NewTicker(350 * time.Millisecond)
	ticker.Stop()
	defer ticker.Stop()
	var tick <-chan time.Time
	wasMinimized := false
	updateTicker := func() {
		watch := a.window != nil && a.minimizeToTray.Load() && !a.isWindowHidden()
		if watch && tick == nil {
			ticker.Reset(350 * time.Millisecond)
			tick = ticker.C
		} else if !watch && tick != nil {
			ticker.Stop()
			tick = nil
			wasMinimized = false
		}
	}
	updateTicker()
	for {
		select {
		case <-a.stopAuto:
			return
		case <-a.windowWake:
			updateTicker()
		case <-tick:
			a.winMu.Lock()
			skip := a.quitting || a.windowHidden || time.Now().Before(a.showGraceUntil)
			a.winMu.Unlock()
			if skip || !a.minimizeToTray.Load() {
				wasMinimized = false
				continue
			}
			state, _ := a.applyWindow(WindowCommand{Kind: windowIsMinimized})
			if state.Minimized && !wasMinimized {
				a.hideToTray()
			}
			wasMinimized = state.Minimized
		}
	}
}

func (a *App) setMinimizeToTray(enabled bool) {
	a.minimizeToTray.Store(enabled)
	a.wakeWindowWatcher()
}

func (a *App) wakeWindowWatcher() {
	select {
	case a.windowWake <- struct{}{}:
	default:
	}
}

func (a *App) applyGlassPillSettings(cfg model.Settings) {
	if a.pillCtrl != nil {
		a.pillCtrl.SetTheme(cfg.Theme)
		a.pillCtrl.SetPosition(cfg.GlassPillPosition)
		a.pillCtrl.SetEnabled(cfg.GlassPillEnabled)
		a.pillCtrl.Update(a.timerEngine.Snapshot(a.syncedNow()), false)
	}
	if a.trayCtrl != nil {
		a.trayCtrl.SetPillEnabled(cfg.GlassPillEnabled)
	}
}

func (a *App) ToggleGlassPill() (bool, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return false, err
	}
	cfg.GlassPillEnabled = !cfg.GlassPillEnabled
	saved, err := a.store.SaveSettings(cfg)
	if err != nil {
		return false, err
	}
	a.applyGlassPillSettings(saved)
	a.emitUI("settings:changed", saved)
	return saved.GlassPillEnabled, nil
}

func (a *App) refreshTray(pulse bool) {
	snap := a.timerEngine.Snapshot(a.syncedNow())
	a.trayCtrl.Update(snap, !a.isWindowHidden(), pulse)
	if a.pillCtrl != nil {
		a.pillCtrl.Update(snap, pulse)
	}
}

func (a *App) emitTimerSnapshot() model.TimerSnapshot {
	snap := a.timerEngine.Snapshot(a.syncedNow())
	a.trayCtrl.Update(snap, !a.isWindowHidden(), false)
	if a.pillCtrl != nil {
		a.pillCtrl.Update(snap, false)
	}
	a.emitUI("timer:state", snap)
	select {
	case a.timerWake <- struct{}{}:
	default:
	}
	return snap
}

func (a *App) emitDataRefresh() {
	revision := a.dataRevision.Add(1)
	a.emitUI("data:refresh", revision)
}

func (a *App) EnterMiniMode() {
	a.showWindow(true)
}

func (a *App) ExitMiniMode() {
	a.miniMu.Lock()
	defer a.miniMu.Unlock()
	if !a.isMini || a.window == nil {
		return
	}
	a.isMini = false
	_, _ = a.applyWindow(WindowCommand{Kind: windowSetMini})
}

func (a *App) OpenExternalURL(url string) {
	if strings.HasPrefix(url, "https://") {
		_, _ = a.applyWindow(WindowCommand{Kind: windowOpenURL, URL: url})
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
