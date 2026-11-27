package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/remote"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/stats"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) syncedNow() time.Time {
	if a.cloudSync != nil {
		return a.cloudSync.ServerNow()
	}
	return time.Now()
}

func (a *App) cloudPollLoop() {
	if cfg, err := a.store.GetSettings(); err == nil && a.cloudSync != nil && cfg.CloudSyncEnabled {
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
			if err == nil && a.cloudSync != nil && cfg.CloudSyncEnabled {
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
	now := a.syncedNow()
	st, _ := a.store.GetTimerState()
	if st == nil || strings.TrimSpace(st.Key) == "" {
		a.timerEngine.Restore(nil, "", "", "", 0, now)
		a.ensureDefaultTimerSelection()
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
	a.ensureDefaultTimerSelection()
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
	now := a.syncedNow()
	st := stats.Compute(problems, sessions, topics, cfg, seed, now)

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
	tState := a.timerEngine.State()
	var tStatePtr *model.TimerState
	if tState.Key != "" {
		tStatePtr = &tState
	}
	return remote.StatePayload{
		TimerState:      tStatePtr,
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
