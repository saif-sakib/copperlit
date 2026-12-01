package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/cloudsync"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func (a *App) syncedNow() time.Time {
	if a.cloudSync != nil {
		return a.cloudSync.ServerNow()
	}
	return time.Now()
}

func (a *App) cloudPollLoop() {
	if cfg, err := a.store.GetSettings(); err == nil && a.cloudSync != nil && cloudsync.IsConfigured(cfg) {
		select {
		case <-time.After(1500 * time.Millisecond):
			a.runBackgroundCloudSync(false)
		case <-a.stopAuto:
			return
		}
	}

	cloudPollTicker := time.NewTicker(6 * time.Second)
	defer cloudPollTicker.Stop()

	for {
		select {
		case <-a.stopAuto:
			return
		case <-cloudPollTicker.C:
			cfg, err := a.store.GetSettings()
			if err == nil && a.cloudSync != nil && cloudsync.IsConfigured(cfg) {
				a.runBackgroundCloudSync(true)
			}
		}
	}
}

func (a *App) autoSyncLoop() {
	cfg, err := a.store.GetSettings()
	if err == nil && cfg.AutoSyncOnLaunch && strings.TrimSpace(cfg.Handle) != "" {
		select {
		case <-time.After(1500 * time.Millisecond):
			a.runBackgroundSync()
		case <-a.stopAuto:
			return
		}
	}

	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-a.stopAuto:
			return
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
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	now := a.syncedNow()
	st, _ := a.store.GetTimerState()
	if st == nil || strings.TrimSpace(st.Key) == "" {
		a.timerEngine.Restore(nil, "", "", "", 0, now)
		a.selectDefaultTimer()
		a.emitTimerSnapshot()
		return
	}
	if st.Kind == model.TimerKindTopic {
		if t, err := a.store.GetStudyTopic(st.Key); err == nil {
			a.timerEngine.Restore(st, t.Name, t.Category, t.Color, 0, now)
			a.emitTimerSnapshot()
			return
		}
	} else {
		if p, err := a.store.GetProblem(st.Key); err == nil {
			a.timerEngine.Restore(st, p.Name, "Codeforces", "#f59e0b", p.Rating, now)
			a.emitTimerSnapshot()
			return
		}
	}
	a.timerEngine.Restore(nil, "", "", "", 0, now)
	a.selectDefaultTimer()
	a.emitTimerSnapshot()
}

func (a *App) touchAndSaveTimerState() {
	devID := ""
	if a.cloudSync != nil {
		devID = a.cloudSync.EnsureDeviceID()
	}
	st := a.timerEngine.Touch(a.syncedNow(), devID)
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
	cfg, err := a.store.GetSettings()
	if err != nil || !cloudsync.IsConfigured(cfg) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var (
		res model.CloudSyncResult
	)
	if pollOnly {
		res, err = a.cloudSync.SyncPoll(ctx)
	} else {
		res, err = a.cloudSync.SyncNow(ctx)
	}
	if err == nil && res.NotModified {
		return
	}
	a.applyCloudSyncResult(res)
	a.emitUI("cloud:synced", a.cloudSync.Status())
}

func (a *App) applyCloudSyncResult(res model.CloudSyncResult) {
	if res.TimerUpdated {
		a.applySyncedTimerState()
	}
	if res.PulledProblems > 0 || res.PulledTopics > 0 || res.PulledSessions > 0 || res.DeletedItems > 0 || res.SettingsUpdated {
		if !res.TimerUpdated {
			a.ensureDefaultTimerSelection()
			a.emitTimerSnapshot()
		}
		a.emitDataRefresh()
	}
	if res.SettingsUpdated {
		if cfg, err := a.store.GetSettings(); err == nil {
			a.setMinimizeToTray(cfg.MinimizeToTray)
			a.emitUI("settings:changed", cfg)
		}
	}
}

func (a *App) scheduleCloudSync() {
	a.scheduleCloudSyncDelay(1500 * time.Millisecond)
}

func (a *App) scheduleCloudSyncFast() {
	a.scheduleCloudSyncDelay(500 * time.Millisecond)
}

func (a *App) flushPendingCloudSync() {
	a.cloudDebounceMu.Lock()
	pending := a.cloudDebounceTmr != nil
	if a.cloudDebounceTmr != nil {
		a.cloudDebounceTmr.Stop()
		a.cloudDebounceTmr = nil
	}
	a.cloudDebounceMu.Unlock()

	if !pending || a.cloudSync == nil || !a.cloudSync.Status().Connected {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	_, _ = a.cloudSync.SyncNow(ctx)
}

func (a *App) scheduleCloudSyncDelay(delay time.Duration) {
	if a.cloudSync == nil || a.isQuitting() {
		return
	}
	cfg, err := a.store.GetSettings()
	if err != nil || !cloudsync.IsConfigured(cfg) {
		return
	}
	a.cloudDebounceMu.Lock()
	if a.cloudDebounceTmr != nil {
		a.cloudDebounceTmr.Stop()
	}
	var scheduled *time.Timer
	scheduled = time.AfterFunc(delay, func() {
		a.cloudDebounceMu.Lock()
		current := a.cloudDebounceTmr == scheduled
		a.cloudDebounceMu.Unlock()
		if current && !a.isQuitting() {
			a.runBackgroundCloudSync(false)
		}
		a.cloudDebounceMu.Lock()
		if a.cloudDebounceTmr == scheduled && !a.isQuitting() {
			a.cloudDebounceTmr = nil
		}
		a.cloudDebounceMu.Unlock()
	})
	a.cloudDebounceTmr = scheduled
	a.cloudDebounceMu.Unlock()
}

func (a *App) runBackgroundSync() {
	_, _ = a.SyncNow()
}

func (a *App) finishCodeforcesSync(result model.SyncResult) {
	a.ensureDefaultTimerSelection()
	a.emitTimerSnapshot()
	if result.Added+result.Tried+result.Refreshed+result.AutoSolved+result.Reverted+result.Scheduled > 0 {
		a.emitDataRefresh()
	}
	if len(result.AutoSolvedProblems) > 0 {
		a.celebrateSolved(result.AutoSolvedProblems, 0, "sync")
	}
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
		a.emitUI("cloud:synced", st)
	}
	return st, err
}

func (a *App) ConnectGoogleDrive(clientID, clientSecret string) (model.CloudSyncStatus, error) {
	if a.cloudSync == nil {
		return model.CloudSyncStatus{}, fmt.Errorf("cloud sync unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	st, err := a.cloudSync.ConnectGoogleDrive(ctx, clientID, clientSecret, a.OpenExternalURL)
	if err == nil {
		a.applySyncedTimerState()
		a.emitDataRefresh()
		a.emitUI("cloud:synced", st)
	}
	return st, err
}

func (a *App) DisconnectCloudSync() (model.CloudSyncStatus, error) {
	if a.cloudSync == nil {
		return model.CloudSyncStatus{}, fmt.Errorf("cloud sync unavailable")
	}
	st, err := a.cloudSync.Disconnect()
	if err == nil {
		a.emitUI("cloud:synced", st)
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
	a.applyCloudSyncResult(res)
	a.emitUI("cloud:synced", a.cloudSync.Status())
	return res, err
}

func (a *App) UpdateCloudPWAURL(pwaURL string) (model.CloudSyncStatus, error) {
	if a.cloudSync == nil {
		return model.CloudSyncStatus{}, fmt.Errorf("cloud sync unavailable")
	}
	st, err := a.cloudSync.UpdatePWAURL(pwaURL)
	if err == nil {
		a.emitUI("cloud:synced", st)
	}
	return st, err
}
