package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/cloudsync"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/codeforces"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/export"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/notify"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/remote"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/secrets"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/stats"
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
	trayCtrl         *tray.Controller
	remoteSrv        *remote.Server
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
	stopAuto         chan struct{}
	stopOnce         sync.Once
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
		cloudSync:   cloudsync.NewService(store, store.DataDir()),
		savedW:      1180,
		savedH:      720,
		stopAuto:    make(chan struct{}),
	}

	app.restoreInitialTimer()
	app.remoteSrv = remote.NewServer(app, appIconPNG)
	app.remoteSrv.SetToken(app.ensureRemoteToken())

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

func (a *App) restoreInitialTimer() {
	st, _ := a.store.GetTimerState()
	if st != nil && st.Key != "" {
		if st.Kind == model.TimerKindTopic {
			if t, err := a.store.GetStudyTopic(st.Key); err == nil {
				a.timerEngine.Restore(st, t.Name, t.Category, t.Color, 0, time.Now())
				return
			}
		} else {
			if p, err := a.store.GetProblem(st.Key); err == nil {
				a.timerEngine.Restore(st, p.Name, "Codeforces", "#f59e0b", p.Rating, time.Now())
				return
			}
		}
	}
	a.ensureDefaultTimerSelection()
}

func (a *App) ensureDefaultTimerSelection() {
	cur := a.timerEngine.State()
	if cur.Key != "" {
		return
	}
	cfg, err := a.store.GetSettings()
	if err == nil {
		if problems, err := a.store.ListProblems(); err == nil && len(problems) > 0 {
			seed, _ := a.store.GetMeta("shuffle_seed")
			planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)
			for _, p := range problems {
				if p.Status == model.StatusDoing || p.Status == model.StatusTodo {
					_ = a.timerEngine.SelectTarget(model.TimerKindProblem, p.Key, p.Name, "Codeforces", "#f59e0b", p.Rating)
					return
				}
			}
		}
	}
	if topics, err := a.store.ListStudyTopics(); err == nil && len(topics) > 0 {
		t := topics[0]
		_ = a.timerEngine.SelectTarget(model.TimerKindTopic, t.ID, t.Name, t.Category, t.Color, 0)
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.trayCtrl.Start()
	a.refreshTray(false)
	if cfg, err := a.store.GetSettings(); err == nil && cfg.RemoteEnabled {
		a.applyRemoteSettings(cfg)
	}
	go a.timerLoop()
	go a.minimizeWatcher()
	go a.autoSyncLoop()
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
	a.winMu.Lock()
	a.quitting = true
	a.winMu.Unlock()

	a.stopOnce.Do(func() { close(a.stopAuto) })
	a.stopCloudDebounce()
	if a.remoteSrv != nil {
		a.remoteSrv.Stop()
	}
	a.trayCtrl.Stop()
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

func (a *App) timerLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	pulse := false
	for {
		select {
		case <-a.stopAuto:
			return
		case now := <-ticker.C:
			justTriggered, snap := a.timerEngine.CheckOvertime(now)
			if !snap.Running {
				continue
			}
			pulse = !pulse
			if justTriggered {
				cfg, err := a.store.GetSettings()
				title := "Timer Finished"
				body := "Countdown complete — now counting overtime."
				if snap.ProblemName != "" {
					body = snap.ProblemName + " — now counting overtime."
				}
				if err != nil || cfg.NotificationsEnabled {
					notify.Send(title, body)
				}
				if err != nil || cfg.SoundEnabled {
					notify.PlayAlertSound()
				}
				if a.ctx != nil {
					runtime.EventsEmit(a.ctx, "timer:overtime", snap)
				}
			}
			a.trayCtrl.Update(snap, !a.isWindowHidden(), pulse)
		}
	}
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
			cfg, err := a.store.GetSettings()
			if err != nil || !cfg.MinimizeToTray {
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
	snap := a.timerEngine.Snapshot(time.Now())
	a.trayCtrl.Update(snap, !a.isWindowHidden(), pulse)
}

func (a *App) emitTimerSnapshot() model.TimerSnapshot {
	snap := a.timerEngine.Snapshot(time.Now())
	a.trayCtrl.Update(snap, !a.isWindowHidden(), false)
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "timer:state", snap)
	}
	return snap
}

func (a *App) emitDataRefresh() {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "data:refresh", true)
	}
}

func (a *App) autoSyncLoop() {
	cfg, err := a.store.GetSettings()
	if err == nil && a.cloudSync != nil && cfg.CloudSyncEnabled {
		go func() {
			select {
			case <-time.After(2 * time.Second):
				a.runBackgroundCloudSync(false)
			case <-a.stopAuto:
			}
		}()
	}

	if err == nil && cfg.AutoSyncOnLaunch && strings.TrimSpace(cfg.Handle) != "" {
		select {
		case <-time.After(1500 * time.Millisecond):
			a.runBackgroundSync()
		case <-a.stopAuto:
			return
		}
	}

	cloudPollTicker := time.NewTicker(15 * time.Second)
	defer cloudPollTicker.Stop()

	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-a.stopAuto:
			return
		case <-cloudPollTicker.C:
			cfg, err := a.store.GetSettings()
			if err == nil && a.cloudSync != nil && cfg.CloudSyncEnabled {
				a.runBackgroundCloudSync(true)
			}
		case <-ticker.C:
			cfg, err := a.store.GetSettings()
			if err != nil {
				continue
			}
			if cfg.AutoSyncMinutes <= 0 || strings.TrimSpace(cfg.Handle) == "" {
				continue
			}
			lastAtStr, _ := a.store.GetMeta("last_sync_at")
			if lastAtStr != "" {
				if lastAt, err := time.Parse(time.RFC3339, lastAtStr); err == nil {
					if time.Since(lastAt) < time.Duration(cfg.AutoSyncMinutes)*time.Minute {
						continue
					}
				}
			}
			a.runBackgroundSync()
		}
	}
}

func (a *App) applySyncedTimerState() {
	st, _ := a.store.GetTimerState()
	if st == nil || strings.TrimSpace(st.Key) == "" {
		a.timerEngine.Restore(nil, "", "", "", 0, time.Now())
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
		return
	}
	if st.Kind == model.TimerKindTopic {
		if t, err := a.store.GetStudyTopic(st.Key); err == nil {
			a.timerEngine.Restore(st, t.Name, t.Category, t.Color, 0, time.Now())
			a.emitTimerSnapshot()
			return
		}
	} else {
		if p, err := a.store.GetProblem(st.Key); err == nil {
			a.timerEngine.Restore(st, p.Name, "Codeforces", "#f59e0b", p.Rating, time.Now())
			a.emitTimerSnapshot()
			return
		}
	}
	a.timerEngine.Restore(nil, "", "", "", 0, time.Now())
	a.ensureDefaultTimerSelection()
	a.emitTimerSnapshot()
}

func (a *App) touchAndSaveTimerState() {
	devID := ""
	if a.cloudSync != nil {
		devID = a.cloudSync.EnsureDeviceID()
	}
	st := a.timerEngine.Touch(time.Now(), devID)
	if st.Key == "" {
		_ = a.store.ClearTimerState()
	} else {
		_ = a.store.SaveTimerState(&st)
	}
	a.scheduleCloudSyncFast()
}

func (a *App) runBackgroundCloudSync(pollOnly bool) {
	if a.cloudSync == nil || a.isQuitting() {
		return
	}
	st := a.cloudSync.Status()
	if !st.Connected {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var (
		res model.CloudSyncResult
		err error
	)
	if pollOnly {
		res, err = a.cloudSync.SyncPoll(ctx)
	} else {
		res, err = a.cloudSync.SyncNow(ctx)
	}
	if err == nil && res.NotModified {
		return
	}
	if err == nil {
		if res.TimerUpdated {
			a.applySyncedTimerState()
		}
		if res.PulledProblems > 0 || res.PulledTopics > 0 || res.PulledSessions > 0 || res.DeletedItems > 0 {
			a.ensureDefaultTimerSelection()
			a.emitTimerSnapshot()
			a.emitDataRefresh()
		}
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "cloud:synced", a.cloudSync.Status())
	}
}

func (a *App) scheduleCloudSync() {
	a.scheduleCloudSyncDelay(3 * time.Second)
}

func (a *App) scheduleCloudSyncFast() {
	a.scheduleCloudSyncDelay(800 * time.Millisecond)
}

func (a *App) scheduleCloudSyncDelay(delay time.Duration) {
	if a.cloudSync == nil || a.isQuitting() {
		return
	}
	cfg, err := a.store.GetSettings()
	if err != nil || !cfg.CloudSyncEnabled || strings.TrimSpace(cfg.CloudGistID) == "" {
		return
	}
	a.cloudDebounceMu.Lock()
	if a.cloudDebounceTmr != nil {
		a.cloudDebounceTmr.Stop()
	}
	a.cloudDebounceTmr = time.AfterFunc(delay, func() {
		if !a.isQuitting() {
			a.runBackgroundCloudSync(false)
		}
	})
	a.cloudDebounceMu.Unlock()
}

func (a *App) runBackgroundSync() {
	res, err := a.syncer.SyncNow(func(stage, message string) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "sync:progress", model.SyncProgress{Stage: stage, Message: message})
		}
	})
	if err == nil {
		a.syncCloudAfterCFSync(&res)
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
	}
	if a.ctx != nil {
		if err != nil {
			runtime.EventsEmit(a.ctx, "sync:error", err.Error())
		} else {
			runtime.EventsEmit(a.ctx, "sync:completed", res)
		}
	}
}

func (a *App) syncCloudAfterCFSync(res *model.SyncResult) {
	if a.cloudSync == nil || !a.cloudSync.Status().Connected {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cRes, cErr := a.cloudSync.SyncNow(ctx)
	if cErr != nil {
		res.Warnings = append(res.Warnings, "Cloud sync: "+cErr.Error())
	} else {
		if cRes.TimerUpdated {
			a.applySyncedTimerState()
		}
		if cRes.PulledSessions > 0 || cRes.PulledProblems > 0 || cRes.PulledTopics > 0 || cRes.DeletedItems > 0 {
			a.emitDataRefresh()
		}
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "cloud:synced", a.cloudSync.Status())
	}
}

func (a *App) GetBootstrap() (model.Bootstrap, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return model.Bootstrap{}, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return model.Bootstrap{}, err
	}
	topics, err := a.store.ListStudyTopics()
	if err != nil {
		return model.Bootstrap{}, err
	}
	sessions, err := a.store.ListStudySessions()
	if err != nil {
		return model.Bootstrap{}, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)
	st := stats.Compute(problems, sessions, topics, cfg, seed, time.Now())

	a.ensureDefaultTimerSelection()
	snap := a.timerEngine.Snapshot(time.Now())
	tState := a.timerEngine.State()
	var tStatePtr *model.TimerState
	if tState.Key != "" {
		tStatePtr = &tState
	}

	vjUser, _ := a.store.GetMeta("vjudge_user")
	lastAt, _ := a.store.GetMeta("last_sync_at")
	lastSum, _ := a.store.GetMeta("last_sync_summary")

	return model.Bootstrap{
		AppVersion:      model.AppVersion,
		Settings:        cfg,
		Problems:        problems,
		StudyTopics:     topics,
		Stats:           st,
		TimerState:      tStatePtr,
		TimerSnapshot:   snap,
		Vjudge:          model.VjudgeStatus{Connected: vjUser != "", Username: vjUser},
		CloudSync:       a.cloudSync.Status(),
		LastSyncAt:      lastAt,
		LastSyncSummary: lastSum,
	}, nil
}

func (a *App) ListProblems(sortBy string) ([]model.Problem, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return nil, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return nil, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, sortBy, cfg.PlanOrder, seed)
	return problems, nil
}

func (a *App) GetDashboardStats() (model.DashboardStats, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return model.DashboardStats{}, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return model.DashboardStats{}, err
	}
	topics, err := a.store.ListStudyTopics()
	if err != nil {
		return model.DashboardStats{}, err
	}
	sessions, err := a.store.ListStudySessions()
	if err != nil {
		return model.DashboardStats{}, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	return stats.Compute(problems, sessions, topics, cfg, seed, time.Now()), nil
}

func (a *App) SyncNow() (model.SyncResult, error) {
	res, err := a.syncer.SyncNow(func(stage, message string) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "sync:progress", model.SyncProgress{Stage: stage, Message: message})
		}
	})
	if err == nil {
		a.syncCloudAfterCFSync(&res)
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
	}
	return res, err
}

func (a *App) Replan(order string, reshuffle bool) (int, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return 0, err
	}
	if order != "" {
		cfg.PlanOrder = order
		cfg, err = a.store.SaveSettings(cfg)
		if err != nil {
			return 0, err
		}
	}
	if reshuffle {
		newSeed := strconv.FormatInt(time.Now().UnixNano(), 36)
		if err := a.store.SetMeta("shuffle_seed", newSeed); err != nil {
			return 0, err
		}
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	problems, err := a.store.ListProblems()
	if err != nil {
		return 0, err
	}
	updates := planner.PlanDeadlines(problems, cfg, seed, true, time.Now())
	if err := a.store.BulkUpdateDeadlines(updates); err != nil {
		return 0, err
	}
	a.scheduleCloudSync()
	return len(updates), nil
}

func (a *App) UpdateProblemStatus(key, status string) (model.Problem, error) {
	p, err := a.store.SetProblemStatus(key, status)
	if err == nil {
		a.timerEngine.UpdateProblemMeta(p.Key, p.Name, p.Rating)
		a.refreshTray(false)
		a.scheduleCloudSync()
	}
	return p, err
}

func (a *App) UpdateProblemDetails(key, notes, deadline string, timeMinutes int, status string) (model.Problem, error) {
	prev, prevErr := a.store.GetProblem(key)
	p, err := a.store.UpdateProblemDetails(key, notes, deadline, timeMinutes, status)
	if err == nil {
		if prevErr == nil && p.TimeMinutes > prev.TimeMinutes {
			delta := p.TimeMinutes - prev.TimeMinutes
			_, _ = a.store.AddStudySession(model.StudySession{
				Kind:      model.TimerKindProblem,
				RefKey:    p.Key,
				Title:     p.Name,
				Category:  "Codeforces",
				Color:     "#f59e0b",
				StudyDate: time.Now().In(time.Local).Format("2006-01-02"),
				Minutes:   delta,
				Notes:     "Problem time update",
			})
		}
		a.timerEngine.UpdateProblemMeta(p.Key, p.Name, p.Rating)
		a.refreshTray(false)
		a.scheduleCloudSync()
	}
	return p, err
}

func (a *App) AddManualProblem(input string) (model.Problem, error) {
	cid, idx, ok := codeforces.ParseProblemInput(input)
	if !ok {
		return model.Problem{}, fmt.Errorf("enter a Codeforces URL or problem key like 2042C or 2042#C")
	}
	key := fmt.Sprintf("%d#%s", cid, idx)
	if existing, err := a.store.GetProblem(key); err == nil {
		return existing, nil
	}

	name := fmt.Sprintf("Problem %d%s", cid, idx)
	rating := 0
	contestName := fmt.Sprintf("Contest %d", cid)
	contestDate := ""
	tags := []string{}

	if pset, err := a.cf.GetProblemset(); err == nil {
		for _, p := range pset {
			if p.ContestID == cid && strings.EqualFold(p.Index, idx) {
				name = p.Name
				rating = p.Rating
				if p.Tags != nil {
					tags = p.Tags
				}
				break
			}
		}
	}
	if contests, err := a.cf.GetContests(); err == nil {
		for _, c := range contests {
			if c.ID == cid {
				contestName = c.Name
				if c.StartTimeSeconds > 0 {
					contestDate = time.Unix(c.StartTimeSeconds, 0).In(time.Local).Format("2006-01-02")
				}
				break
			}
		}
	}

	p := model.Problem{
		Key:         key,
		ContestID:   cid,
		Index:       idx,
		Name:        name,
		Rating:      rating,
		ContestName: contestName,
		ContestDate: contestDate,
		Deadline:    time.Now().AddDate(0, 0, 1).Format("2006-01-02"),
		Status:      model.StatusTodo,
		Source:      "Manual",
		Tags:        tags,
	}
	if err := a.store.UpsertProblem(p); err != nil {
		return model.Problem{}, err
	}
	created, err := a.store.GetProblem(key)
	if err == nil {
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
		a.scheduleCloudSync()
	}
	return created, err
}

func (a *App) DeleteProblem(key string) error {
	if err := a.store.DeleteProblem(key); err != nil {
		return err
	}
	st := a.timerEngine.State()
	if st.Kind != model.TimerKindTopic && st.Key == key {
		a.timerEngine.Reset()
		_ = a.timerEngine.Select("", "", 0)
		_ = a.store.ClearTimerState()
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
	}
	a.scheduleCloudSync()
	return nil
}

// --- Authoritative Timer APIs (shared between UI & System Tray) ---

func (a *App) GetTimerSnapshot() model.TimerSnapshot {
	return a.timerEngine.Snapshot(time.Now())
}

func (a *App) TimerSelect(key string) (model.TimerSnapshot, error) {
	if key == "" {
		return a.timerEngine.Snapshot(time.Now()), nil
	}
	p, err := a.store.GetProblem(key)
	if err != nil {
		return model.TimerSnapshot{}, err
	}
	if err := a.timerEngine.Select(p.Key, p.Name, p.Rating); err != nil {
		return model.TimerSnapshot{}, err
	}
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot(), nil
}

func (a *App) TimerSelectTopic(topicID string) (model.TimerSnapshot, error) {
	if topicID == "" {
		return a.timerEngine.Snapshot(time.Now()), nil
	}
	t, err := a.store.GetStudyTopic(topicID)
	if err != nil {
		return model.TimerSnapshot{}, err
	}
	if err := a.timerEngine.SelectTarget(model.TimerKindTopic, t.ID, t.Name, t.Category, t.Color, 0); err != nil {
		return model.TimerSnapshot{}, err
	}
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot(), nil
}

func (a *App) TimerToggle() (model.TimerSnapshot, error) {
	st := a.timerEngine.State()
	if st.Key == "" {
		a.ensureDefaultTimerSelection()
		st = a.timerEngine.State()
		if st.Key == "" {
			return model.TimerSnapshot{}, fmt.Errorf("no study topic or problem selected")
		}
	}
	running, key, nextState := a.timerEngine.Toggle(time.Now())
	if running && key != "" && nextState.Kind != model.TimerKindTopic {
		if p, err := a.store.GetProblem(key); err == nil && (p.Status == "" || p.Status == model.StatusTodo) {
			_, _ = a.store.SetProblemStatus(key, model.StatusDoing)
			a.emitDataRefresh()
		}
	}
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot(), nil
}

func (a *App) TimerReset() model.TimerSnapshot {
	_ = a.timerEngine.Reset()
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSetMode(mode string) model.TimerSnapshot {
	_ = a.timerEngine.SetMode(mode, time.Now())
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSetLimit(limitMin int) model.TimerSnapshot {
	_ = a.timerEngine.SetLimit(limitMin, time.Now())
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSaveCurrent(markSolved bool) (model.TimerSaveResult, error) {
	cur := a.timerEngine.State()
	allowZero := markSolved && cur.Kind != model.TimerKindTopic
	kind, key, _, _, _, mins, err := a.timerEngine.ConsumeTargetForSave(time.Now(), allowZero)
	if err != nil {
		return model.TimerSaveResult{}, err
	}
	today := time.Now().In(time.Local).Format("2006-01-02")

	if kind == model.TimerKindTopic {
		t, err := a.store.AddStudyTopicTime(key, mins)
		if err != nil {
			return model.TimerSaveResult{}, err
		}
		var sessPtr *model.StudySession
		if mins > 0 {
			if sess, sErr := a.store.AddStudySession(model.StudySession{
				Kind:      model.TimerKindTopic,
				RefKey:    key,
				Title:     t.Name,
				Category:  t.Category,
				Color:     t.Color,
				StudyDate: today,
				Minutes:   mins,
			}); sErr == nil {
				sessPtr = &sess
			}
		}
		a.timerEngine.UpdateTargetMeta(model.TimerKindTopic, key, t.Name, t.Category, t.Color, 0)
		a.touchAndSaveTimerState()
		a.emitTimerSnapshot()
		a.emitDataRefresh()
		return model.TimerSaveResult{
			Kind:         kind,
			MinutesSaved: mins,
			TotalMinutes: t.TotalMinutes,
			Title:        t.Name,
			MarkedSolved: false,
			Topic:        &t,
			Session:      sessPtr,
		}, nil
	}

	p, err := a.store.AddProblemTime(key, mins, markSolved)
	if err != nil {
		return model.TimerSaveResult{}, err
	}
	var sessPtr *model.StudySession
	if mins > 0 {
		if sess, sErr := a.store.AddStudySession(model.StudySession{
			Kind:      model.TimerKindProblem,
			RefKey:    p.Key,
			Title:     p.Name,
			Category:  "Codeforces",
			Color:     "#f59e0b",
			StudyDate: today,
			Minutes:   mins,
		}); sErr == nil {
			sessPtr = &sess
		}
	}
	if markSolved {
		_ = a.timerEngine.Select("", "", 0)
		a.ensureDefaultTimerSelection()
	}
	a.touchAndSaveTimerState()
	a.emitTimerSnapshot()
	a.emitDataRefresh()
	return model.TimerSaveResult{
		Kind:         kind,
		MinutesSaved: mins,
		TotalMinutes: p.TimeMinutes,
		Title:        p.Name,
		MarkedSolved: markSolved,
		Problem:      &p,
		Session:      sessPtr,
	}, nil
}

// --- Study Topics & Manual Study Sessions ---

func (a *App) ListStudyTopics() ([]model.StudyTopic, error) {
	return a.store.ListStudyTopics()
}

func (a *App) CreateStudyTopic(name, category, color string) (model.StudyTopic, error) {
	t, err := a.store.CreateStudyTopic(name, category, color)
	if err == nil {
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return t, err
}

func (a *App) UpdateStudyTopic(id, name, category, color string) (model.StudyTopic, error) {
	t, err := a.store.UpdateStudyTopic(id, name, category, color)
	if err == nil {
		a.timerEngine.UpdateTargetMeta(model.TimerKindTopic, t.ID, t.Name, t.Category, t.Color, 0)
		a.emitTimerSnapshot()
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return t, err
}

func (a *App) DeleteStudyTopic(id string) error {
	if err := a.store.DeleteStudyTopic(id); err != nil {
		return err
	}
	st := a.timerEngine.State()
	if st.Kind == model.TimerKindTopic && st.Key == id {
		a.timerEngine.Reset()
		_ = a.timerEngine.Select("", "", 0)
		_ = a.store.ClearTimerState()
		a.ensureDefaultTimerSelection()
		a.emitTimerSnapshot()
	}
	a.emitDataRefresh()
	a.scheduleCloudSync()
	return nil
}

func (a *App) LogManualStudySession(
	kind, refKey, title, category, color, studyDate string,
	minutes int,
	notes string,
) (model.StudySession, error) {
	if minutes <= 0 {
		return model.StudySession{}, fmt.Errorf("minutes must be positive")
	}
	if strings.TrimSpace(studyDate) == "" {
		studyDate = time.Now().In(time.Local).Format("2006-01-02")
	}

	if kind == model.TimerKindProblem && refKey != "" {
		if p, err := a.store.GetProblem(refKey); err == nil {
			title = p.Name
			category = "Codeforces"
			color = "#f59e0b"
			_, _ = a.store.AddProblemTime(refKey, minutes, false)
		}
	} else {
		kind = model.TimerKindTopic
		if refKey != "" {
			if t, err := a.store.GetStudyTopic(refKey); err == nil {
				title = t.Name
				category = t.Category
				color = t.Color
				_, _ = a.store.AddStudyTopicTime(refKey, minutes)
			}
		}
	}

	sess, err := a.store.AddStudySession(model.StudySession{
		Kind:      kind,
		RefKey:    refKey,
		Title:     title,
		Category:  category,
		Color:     color,
		StudyDate: studyDate,
		Minutes:   minutes,
		Notes:     notes,
	})
	if err == nil {
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return sess, err
}

func (a *App) DeleteStudySession(id int64) error {
	if err := a.store.DeleteStudySession(id); err != nil {
		return err
	}
	a.emitDataRefresh()
	a.scheduleCloudSync()
	return nil
}

func (a *App) ListRecentStudySessions(limit int) ([]model.StudySession, error) {
	return a.store.ListRecentStudySessions(limit)
}

// Legacy compatibility bindings kept clean
func (a *App) TimerStart(key string) (model.Problem, error) {
	p, err := a.store.GetProblem(key)
	if err != nil {
		return model.Problem{}, err
	}
	if p.Status == "" || p.Status == model.StatusTodo {
		return a.store.SetProblemStatus(key, model.StatusDoing)
	}
	return p, nil
}

func (a *App) TimerSave(key string, addMinutes int, markSolved bool) (model.Problem, error) {
	p, err := a.store.AddProblemTime(key, addMinutes, markSolved)
	if err != nil {
		return model.Problem{}, err
	}
	_ = a.store.ClearTimerState()
	a.emitTimerSnapshot()
	a.emitDataRefresh()
	return p, nil
}

func (a *App) TimerSetState(state model.TimerState) error {
	return a.store.SaveTimerState(&state)
}

func (a *App) TimerClearState() error {
	return a.store.ClearTimerState()
}

func (a *App) GetTimerWorkLists() (model.WorkLists, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return model.WorkLists{}, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return model.WorkLists{}, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)

	active := make([]model.Problem, 0)
	upcoming := make([]model.Problem, 0)
	for _, p := range problems {
		switch p.Status {
		case model.StatusDoing:
			active = append(active, p)
		case model.StatusTodo:
			if len(upcoming) < 8 {
				upcoming = append(upcoming, p)
			}
		}
	}
	return model.WorkLists{Active: active, Upcoming: upcoming}, nil
}

func (a *App) GetSettings() (model.Settings, error) {
	return a.store.GetSettings()
}

func (a *App) SaveSettings(cfg model.Settings) (model.Settings, error) {
	saved, err := a.store.SaveSettings(cfg)
	if err == nil {
		a.applyRemoteSettings(saved)
		a.scheduleCloudSync()
	}
	return saved, err
}

// --- Phone Remote Control & Live Sync ---

func (a *App) ensureRemoteToken() string {
	tok, _ := a.store.GetMeta("remote_token")
	if strings.TrimSpace(tok) != "" {
		return tok
	}
	tok = remote.GenerateToken()
	_ = a.store.SetMeta("remote_token", tok)
	return tok
}

func (a *App) applyRemoteSettings(cfg model.Settings) {
	if a.remoteSrv == nil {
		return
	}
	if !cfg.RemoteEnabled {
		a.remoteSrv.Stop()
		return
	}
	port := cfg.RemotePort
	if port < 1024 || port > 65535 {
		port = 18421
	}
	_ = a.remoteSrv.Start(port, a.ensureRemoteToken())
}

func (a *App) RemoteState() (remote.StatePayload, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return remote.StatePayload{}, err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return remote.StatePayload{}, err
	}
	topics, err := a.store.ListStudyTopics()
	if err != nil {
		return remote.StatePayload{}, err
	}
	sessions, err := a.store.ListStudySessions()
	if err != nil {
		return remote.StatePayload{}, err
	}
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)
	st := stats.Compute(problems, sessions, topics, cfg, seed, time.Now())

	activeProblems := make([]model.Problem, 0, 200)
	for _, p := range problems {
		if p.Status == model.StatusDoing || p.Status == model.StatusTodo {
			activeProblems = append(activeProblems, p)
			if len(activeProblems) >= 200 {
				break
			}
		}
	}

	lastAt, _ := a.store.GetMeta("last_sync_at")
	lastSum, _ := a.store.GetMeta("last_sync_summary")
	now := time.Now()
	return remote.StatePayload{
		TimerSnapshot:   a.timerEngine.Snapshot(now),
		Stats:           st,
		StudyTopics:     topics,
		Problems:        activeProblems,
		PlanOrder:       cfg.PlanOrder,
		ShuffleSeed:     seed,
		LastSyncAt:      lastAt,
		LastSyncSummary: lastSum,
		ServerNowMs:     now.UnixMilli(),
	}, nil
}

func (a *App) GetRemoteStatus() model.RemoteStatus {
	tok := a.ensureRemoteToken()
	if a.remoteSrv == nil {
		return model.RemoteStatus{}
	}
	a.remoteSrv.SetToken(tok)
	return a.remoteSrv.Status()
}

func (a *App) SetRemoteConfig(enabled bool, port int) (model.RemoteStatus, error) {
	cfg, err := a.store.GetSettings()
	if err != nil {
		return model.RemoteStatus{}, err
	}
	cfg.RemoteEnabled = enabled
	if port > 0 {
		cfg.RemotePort = port
	}
	saved, err := a.store.SaveSettings(cfg)
	if err != nil {
		return model.RemoteStatus{}, err
	}
	a.applyRemoteSettings(saved)
	return a.remoteSrv.Status(), nil
}

func (a *App) RegenerateRemoteToken() (model.RemoteStatus, error) {
	tok := remote.GenerateToken()
	if err := a.store.SetMeta("remote_token", tok); err != nil {
		return model.RemoteStatus{}, err
	}
	if a.remoteSrv != nil {
		a.remoteSrv.SetToken(tok)
	}
	return a.remoteSrv.Status(), nil
}

// --- Offline-First Batch Push & GitHub Gist Cloud Sync ---

func (a *App) PushOfflineBatch(batch remote.OfflinePushBatch) (remote.OfflinePushResult, error) {
	var out remote.OfflinePushResult

	for _, t := range batch.Topics {
		if t.ID == "" || strings.TrimSpace(t.Name) == "" {
			continue
		}
		existing, err := a.store.GetStudyTopic(t.ID)
		if err != nil {
			t.TotalMinutes = 0
			if uErr := a.store.UpsertStudyTopic(t); uErr == nil {
				out.AppliedTopics++
			}
			continue
		}
		if t.UpdatedAt == "" || t.UpdatedAt > existing.UpdatedAt {
			existing.Name = t.Name
			if t.Category != "" {
				existing.Category = t.Category
			}
			if t.Color != "" {
				existing.Color = t.Color
			}
			existing.Archived = t.Archived
			existing.UpdatedAt = t.UpdatedAt
			if uErr := a.store.UpsertStudyTopic(existing); uErr == nil {
				out.AppliedTopics++
			}
		}
	}

	for _, sess := range batch.Sessions {
		if sess.Minutes <= 0 {
			continue
		}
		created, inserted, err := a.store.InsertStudySessionIfAbsent(sess)
		if err != nil || !inserted {
			continue
		}
		out.AppliedSessions++
		if created.RefKey != "" {
			if created.Kind == model.TimerKindTopic {
				_, _ = a.store.AddStudyTopicTime(created.RefKey, created.Minutes)
			} else {
				_, _ = a.store.AddProblemTime(created.RefKey, created.Minutes, false)
			}
		}
	}

	for _, ps := range batch.ProblemStatuses {
		if ps.Key == "" || !model.IsValidStatus(ps.Status) {
			continue
		}
		existing, err := a.store.GetProblem(ps.Key)
		if err != nil {
			continue
		}
		if ps.UpdatedAt != "" && existing.UpdatedAt != "" && ps.UpdatedAt <= existing.UpdatedAt {
			continue
		}
		existing.Status = ps.Status
		if ps.Status == model.StatusSolved {
			if ps.SolvedAt != "" {
				existing.SolvedAt = ps.SolvedAt
			} else if existing.SolvedAt == "" {
				existing.SolvedAt = time.Now().Format(time.RFC3339)
			}
		} else {
			existing.SolvedAt = ""
		}
		if ps.UpdatedAt != "" {
			existing.UpdatedAt = ps.UpdatedAt
		}
		if err := a.store.UpsertProblem(existing); err == nil {
			out.AppliedProblems++
		}
	}

	for _, cid := range batch.DeletedSessionClientIDs {
		deleted, err := a.store.DeleteStudySessionByClientID(cid)
		if err == nil && deleted {
			out.DeletedSessions++
		}
	}

	a.emitDataRefresh()
	a.scheduleCloudSync()
	st, err := a.RemoteState()
	out.State = st
	return out, err
}

func (a *App) GetCloudSyncStatus() model.CloudSyncStatus {
	if a.cloudSync == nil {
		return model.CloudSyncStatus{}
	}
	return a.cloudSync.Status()
}

func (a *App) ConnectCloudSync(token, gistID, pwaURL string) (model.CloudSyncStatus, error) {
	if a.cloudSync == nil {
		return model.CloudSyncStatus{}, fmt.Errorf("cloud sync unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	st, err := a.cloudSync.Connect(ctx, token, gistID, pwaURL)
	if err == nil {
		a.applySyncedTimerState()
		a.emitDataRefresh()
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "cloud:synced", st)
		}
	}
	return st, err
}

func (a *App) DisconnectCloudSync() (model.CloudSyncStatus, error) {
	if a.cloudSync == nil {
		return model.CloudSyncStatus{}, fmt.Errorf("cloud sync unavailable")
	}
	st, err := a.cloudSync.Disconnect()
	if err == nil && a.ctx != nil {
		runtime.EventsEmit(a.ctx, "cloud:synced", st)
	}
	return st, err
}

func (a *App) SyncCloudNow() (model.CloudSyncResult, error) {
	if a.cloudSync == nil {
		return model.CloudSyncResult{}, fmt.Errorf("cloud sync unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	res, err := a.cloudSync.SyncNow(ctx)
	if err == nil {
		if res.TimerUpdated {
			a.applySyncedTimerState()
		} else {
			a.ensureDefaultTimerSelection()
			a.emitTimerSnapshot()
		}
		a.emitDataRefresh()
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "cloud:synced", a.cloudSync.Status())
	}
	return res, err
}

func (a *App) UpdateCloudPWAURL(pwaURL string) (model.CloudSyncStatus, error) {
	if a.cloudSync == nil {
		return model.CloudSyncStatus{}, fmt.Errorf("cloud sync unavailable")
	}
	st, err := a.cloudSync.UpdatePWAURL(pwaURL)
	if err == nil && a.ctx != nil {
		runtime.EventsEmit(a.ctx, "cloud:synced", st)
	}
	return st, err
}

func (a *App) ConnectVjudge(username, password string) (model.VjudgeStatus, error) {
	user := strings.TrimSpace(username)
	if user == "" || password == "" {
		return model.VjudgeStatus{}, fmt.Errorf("both username and password are required")
	}
	if _, err := a.vj.Login(user, password); err != nil {
		return model.VjudgeStatus{}, err
	}
	if err := secrets.SaveVjudgePassword(a.store.DataDir(), user, password); err != nil {
		return model.VjudgeStatus{}, err
	}
	if err := a.store.SetMeta("vjudge_user", user); err != nil {
		return model.VjudgeStatus{}, err
	}
	return model.VjudgeStatus{Connected: true, Username: user}, nil
}

func (a *App) DisconnectVjudge() error {
	user, _ := a.store.GetMeta("vjudge_user")
	secrets.DeleteVjudgePassword(a.store.DataDir(), user)
	return a.store.DeleteMeta("vjudge_user")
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

func (a *App) ExportBackupJSON() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export Upsolve Tracker Backup (JSON)",
		DefaultFilename: "upsolve-tracker-backup-" + time.Now().Format("2006-01-02") + ".json",
		Filters:         []runtime.FileFilter{{DisplayName: "JSON Files", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	data, err := export.ExportJSON(a.store)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (a *App) ImportBackupJSON() (model.ImportResult, error) {
	if a.ctx == nil {
		return model.ImportResult{}, fmt.Errorf("window not ready")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Import Upsolve Tracker Backup (JSON)",
		Filters: []runtime.FileFilter{{DisplayName: "JSON Files", Pattern: "*.json"}},
	})
	if err != nil || path == "" {
		return model.ImportResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model.ImportResult{}, err
	}
	res, err := export.ImportJSON(a.store, data)
	if err == nil && res.Imported > 0 {
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return res, err
}

func (a *App) ExportProblemsCSV() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Export Problems (CSV)",
		DefaultFilename: "upsolve-tracker-" + time.Now().Format("2006-01-02") + ".csv",
		Filters:         []runtime.FileFilter{{DisplayName: "CSV Files", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	problems, err := a.store.ListProblems()
	if err != nil {
		return "", err
	}
	cfg, _ := a.store.GetSettings()
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)
	data, err := export.ExportCSV(problems)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func (a *App) ImportSheetsCSV() (model.ImportResult, error) {
	if a.ctx == nil {
		return model.ImportResult{}, fmt.Errorf("window not ready")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Import Google Sheets Upsolve Tracker CSV",
		Filters: []runtime.FileFilter{{DisplayName: "CSV Files", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return model.ImportResult{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model.ImportResult{}, err
	}
	res, err := export.ImportSheetsCSV(a.store, data, time.Now())
	if err == nil && res.Imported > 0 {
		a.emitDataRefresh()
		a.scheduleCloudSync()
	}
	return res, err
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
