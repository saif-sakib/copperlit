package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/cloudsync"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/remote"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/stats"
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
	} else {
		// The LAN status still needs the new sync time and summary.
		a.dataRevision.Add(1)
	}
	if len(result.AutoSolvedProblems) > 0 {
		a.celebrateSolved(result.AutoSolvedProblems, 0, "sync")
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

func (a *App) applyRemoteSettings(cfg model.Settings) error {
	if a.remoteSrv == nil {
		return nil
	}
	if !cfg.RemoteEnabled {
		a.remoteSrv.Stop()
		return nil
	}
	port := cfg.RemotePort
	if port < 1024 || port > 65535 {
		port = 18421
	}
	return a.remoteSrv.Start(port, a.ensureRemoteToken())
}

func (a *App) remoteDataVersion(now time.Time) string {
	return a.remoteEpoch + ":" + strconv.FormatUint(a.dataRevision.Load(), 10) + ":" + now.In(time.Local).Format("2006-01-02")
}

func (a *App) RemoteLiveState() remote.LiveState {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	now := a.syncedNow()
	state := remote.LiveState{
		TimerSnapshot: a.timerEngine.Snapshot(now), DataVersion: a.remoteDataVersion(now),
		RoutineRevision: a.routineRevision.Load(),
	}
	if timerState := a.timerEngine.State(); timerState.Key != "" {
		state.TimerState = &timerState
	}
	return state
}

func (a *App) RemoteState() (remote.StatePayload, error) {
	now := a.syncedNow()
	version := a.remoteDataVersion(now)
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
	tombstones, err := a.store.ListTombstones()
	if err != nil {
		return remote.StatePayload{}, err
	}
	sessionTombstones := slices.DeleteFunc(tombstones, func(t model.Tombstone) bool {
		return t.EntityType != "session"
	})
	seed, _ := a.store.GetMeta("shuffle_seed")
	planner.SortProblems(problems, model.SortPriority, cfg.PlanOrder, seed)
	st := stats.Compute(problems, sessions, topics, cfg, seed, now)

	lastAt, _ := a.store.GetMeta("last_sync_at")
	lastSum, _ := a.store.GetMeta("last_sync_summary")
	live := a.RemoteLiveState()
	live.DataVersion = version
	return remote.StatePayload{
		LiveState:         live,
		Stats:             st,
		StudyTopics:       topics,
		Problems:          problems,
		SessionTombstones: sessionTombstones,
		PlanOrder:         cfg.PlanOrder,
		ShuffleSeed:       seed,
		LastSyncAt:        lastAt,
		LastSyncSummary:   lastSum,
		ServerNowMs:       now.UnixMilli(),
	}, nil
}

func (a *App) GetRemoteStatus() model.RemoteStatus {
	a.remoteConfigMu.Lock()
	defer a.remoteConfigMu.Unlock()
	if a.remoteSrv == nil {
		return model.RemoteStatus{}
	}
	a.remoteSrv.SetToken(a.ensureRemoteToken())
	status := a.remoteSrv.Status()
	if !status.Running {
		if cfg, err := a.store.GetSettings(); err == nil {
			status.Port = cfg.RemotePort
		}
	}
	return status
}

func (a *App) SetRemoteConfig(enabled bool, port int) (model.RemoteStatus, error) {
	a.remoteConfigMu.Lock()
	defer a.remoteConfigMu.Unlock()
	previous, err := a.store.GetSettings()
	if err != nil {
		return model.RemoteStatus{}, err
	}
	cfg := previous
	cfg.RemoteEnabled = enabled
	if port > 0 {
		cfg.RemotePort = max(1024, min(65535, port))
	}
	if err := a.applyRemoteSettings(cfg); err != nil {
		_ = a.applyRemoteSettings(previous)
		return model.RemoteStatus{}, err
	}
	if _, err := a.store.SaveSettings(cfg); err != nil {
		_ = a.applyRemoteSettings(previous)
		return model.RemoteStatus{}, err
	}
	status := a.remoteSrv.Status()
	status.Port = cfg.RemotePort
	return status, nil
}

func (a *App) RegenerateRemoteToken() (model.RemoteStatus, error) {
	a.remoteConfigMu.Lock()
	defer a.remoteConfigMu.Unlock()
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
	changed := false
	notify := func() {
		if changed {
			a.emitDataRefresh()
			a.scheduleCloudSync()
			changed = false
		}
	}
	defer notify() // Already committed items are visible even if a later item must be retried.

	for _, topic := range batch.Topics {
		if topic.ID == "" || strings.TrimSpace(topic.Name) == "" {
			continue
		}
		applied, err := a.store.ApplyOfflineStudyTopic(topic)
		if err != nil {
			return out, err
		}
		if applied {
			out.AppliedTopics++
			changed = true
		}
	}

	// Apply the submitted status before logging sessions, which updates the problem's timestamp.
	for _, problem := range batch.ProblemStatuses {
		if problem.Key == "" || !model.IsValidStatus(problem.Status) {
			continue
		}
		applied, err := a.store.ApplyOfflineProblemStatus(problem.Key, problem.Status, problem.SolvedAt, problem.UpdatedAt)
		if err != nil {
			return out, err
		}
		if applied {
			out.AppliedProblems++
			changed = true
		}
	}

	for _, session := range batch.Sessions {
		if session.Minutes <= 0 || strings.TrimSpace(session.ClientID) == "" {
			continue
		}
		if _, inserted, err := a.store.RecordStudySession(session); err != nil {
			return out, err
		} else if inserted {
			out.AppliedSessions++
			changed = true
		}
	}
	for _, id := range batch.DeletedSessionClientIDs {
		if strings.TrimSpace(id) == "" {
			continue
		}
		deleted, err := a.store.DeleteStudySessionByClientID(id)
		if err != nil {
			return out, err
		}
		changed = true // A missing session still needs a deletion marker.
		if deleted {
			out.DeletedSessions++
		}
	}

	notify()
	state, err := a.RemoteState()
	out.State = state
	return out, err
}

func (a *App) MergeRemoteSnapshot(snap model.SyncSnapshot) (remote.SnapshotSyncResponse, error) {
	if a.cloudSync == nil {
		return remote.SnapshotSyncResponse{}, fmt.Errorf("sync engine unavailable")
	}
	merged, res, err := a.cloudSync.MergeRemoteSnapshot(snap)
	if err != nil {
		return remote.SnapshotSyncResponse{}, err
	}
	a.applyCloudSyncResult(res)
	if res.PulledProblems > 0 || res.PulledTopics > 0 || res.PulledSessions > 0 ||
		res.DeletedItems > 0 || res.TimerUpdated || res.SettingsUpdated || res.PushedChanges {
		a.scheduleCloudSyncFast()
	}
	return remote.SnapshotSyncResponse{
		Snapshot:    merged,
		Result:      res,
		ServerNowMs: a.syncedNow().UnixMilli(),
	}, nil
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
