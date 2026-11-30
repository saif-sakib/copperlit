package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/notify"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
)

func (a *App) restoreInitialTimer() {
	now := a.syncedNow()
	st, _ := a.store.GetTimerState()
	if st != nil && st.Key != "" {
		if st.Kind == model.TimerKindTopic {
			if t, err := a.store.GetStudyTopic(st.Key); err == nil {
				a.timerEngine.Restore(st, t.Name, t.Category, t.Color, 0, now)
				return
			}
		} else {
			if p, err := a.store.GetProblem(st.Key); err == nil {
				a.timerEngine.Restore(st, p.Name, "Codeforces", "#f59e0b", p.Rating, now)
				return
			}
		}
	}
}

func (a *App) selectTimerFromWorkspace(workspace model.Workspace) {
	for _, problem := range workspace.Problems {
		if problem.Status == model.StatusTodo || problem.Status == model.StatusDoing {
			_ = a.timerEngine.Select(problem.Key, problem.Name, problem.Rating)
			return
		}
	}
	if len(workspace.StudyTopics) > 0 {
		topic := workspace.StudyTopics[0]
		_ = a.timerEngine.SelectTarget(model.TimerKindTopic, topic.ID, topic.Name, topic.Category, topic.Color, 0)
	}
}

func (a *App) ensureDefaultTimerSelection() {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	a.selectDefaultTimer()
}

func (a *App) selectDefaultTimer() {
	cur := a.timerEngine.State()
	if cur.Key != "" {
		return
	}
	cfg, err := a.store.GetSettings()
	if err == nil {
		if problems, err := a.store.ListPendingProblems(); err == nil && len(problems) > 0 {
			seed, _ := a.store.GetMeta("shuffle_seed")
			p := planner.NextProblems(problems, cfg.PlanOrder, seed, 1)[0]
			_ = a.timerEngine.SelectTarget(model.TimerKindProblem, p.Key, p.Name, "Codeforces", "#f59e0b", p.Rating)
			return
		}
	}
	if topics, err := a.store.ListStudyTopics(); err == nil && len(topics) > 0 {
		t := topics[0]
		_ = a.timerEngine.SelectTarget(model.TimerKindTopic, t.ID, t.Name, t.Category, t.Color, 0)
	}
}

func (a *App) timerLoop() {
	ticker := time.NewTicker(time.Second)
	ticker.Stop()
	defer ticker.Stop()
	var tick <-chan time.Time
	updateTicker := func() {
		running := a.timerEngine.Running()
		if running && tick == nil {
			ticker.Reset(time.Second)
			tick = ticker.C
		} else if !running && tick != nil {
			ticker.Stop()
			tick = nil
		}
	}
	updateTicker()
	pulse := false
	for {
		select {
		case <-a.stopAuto:
			return
		case <-a.timerWake:
			updateTicker()
		case <-tick:
			fired, isReminder, overtimeMin, snap := a.timerEngine.CheckOvertimeAlert(a.syncedNow())
			if !snap.Running {
				updateTicker()
				continue
			}
			pulse = !pulse
			if fired {
				cfg, err := a.store.GetSettings()
				title := "Timer Finished"
				body := "Countdown complete — now counting overtime."
				if isReminder {
					overLabel := formatOvertimeDuration(overtimeMin)
					title = fmt.Sprintf("Overtime Reminder (+%s)", overLabel)
					body = fmt.Sprintf("%s in overtime — still running.", overLabel)
					if snap.ProblemName != "" {
						body = fmt.Sprintf("%s — %s in overtime.", snap.ProblemName, overLabel)
					}
				} else if snap.ProblemName != "" {
					body = snap.ProblemName + " — now counting overtime."
				}
				if err != nil || cfg.NotificationsEnabled {
					notify.Send(title, body)
				}
				nativePlayed := false
				if err != nil || cfg.SoundEnabled {
					nativePlayed = notify.PlaySound(notify.SoundOvertime)
				}
				a.emitUI("timer:overtime", snap, nativePlayed, overtimeMin)
			}
			a.trayCtrl.Update(snap, !a.isWindowHidden(), pulse)
			if a.pillCtrl != nil {
				a.pillCtrl.Update(snap, pulse)
			}
		}
	}
}

func formatOvertimeDuration(mins int) string {
	h := mins / 60
	rem := mins % 60
	switch {
	case h == 0:
		return fmt.Sprintf("%dm", mins)
	case rem == 0:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dh %dm", h, rem)
	}
}

func (a *App) GetTimerSnapshot() model.TimerSnapshot {
	return a.timerEngine.Snapshot(a.syncedNow())
}

func (a *App) TimerSelect(key string) (model.TimerSnapshot, error) {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	if key == "" {
		return a.timerEngine.Snapshot(a.syncedNow()), nil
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
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	if topicID == "" {
		return a.timerEngine.Snapshot(a.syncedNow()), nil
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
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	st := a.timerEngine.State()
	if st.Key == "" {
		a.selectDefaultTimer()
		st = a.timerEngine.State()
		if st.Key == "" {
			return model.TimerSnapshot{}, fmt.Errorf("no study topic or problem selected")
		}
	}
	return a.toggleTimerAt(a.syncedNow()), nil
}

func (a *App) toggleTimerAt(now time.Time) model.TimerSnapshot {
	running, key, nextState := a.timerEngine.Toggle(now)
	if running && key != "" && nextState.Kind != model.TimerKindTopic {
		if p, err := a.store.GetProblem(key); err == nil && (p.Status == "" || p.Status == model.StatusTodo) {
			_, _ = a.store.SetProblemStatus(key, model.StatusDoing)
			a.emitDataRefresh()
		}
	}
	a.touchAndSaveTimerState()
	snap := a.emitTimerSnapshot()
	if key != "" && a.isWindowHidden() {
		if cfg, err := a.store.GetSettings(); err == nil && cfg.SoundEnabled {
			if running {
				notify.PlaySound(notify.SoundStart)
			} else {
				notify.PlaySound(notify.SoundPause)
			}
		}
	}
	return snap
}

func (a *App) TimerReset() model.TimerSnapshot {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	_ = a.timerEngine.Reset()
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSetMode(mode string) model.TimerSnapshot {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	_ = a.timerEngine.SetMode(mode, a.syncedNow())
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSetLimit(limitMin int) model.TimerSnapshot {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	_ = a.timerEngine.SetLimit(limitMin, a.syncedNow())
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSaveCurrent(markSolved bool) (model.TimerSaveResult, error) {
	a.timerMu.Lock()
	now := a.syncedNow()
	today := now.In(time.Local).Format("2006-01-02")
	wasSolved := false
	if markSolved {
		st := a.timerEngine.State()
		if st.Kind != model.TimerKindTopic && st.Key != "" {
			if prev, prevErr := a.store.GetProblem(st.Key); prevErr == nil && prev.Status == model.StatusSolved {
				wasSolved = true
			}
		}
	}
	var result model.TimerSaveResult
	err := a.timerEngine.Save(now, markSolved, a.cloudSync.EnsureDeviceID(), func(next model.TimerState, minutes int, solved bool) error {
		var err error
		result, err = a.store.SaveTimerStudy(next, minutes, solved, today)
		return err
	})
	if err != nil {
		a.timerMu.Unlock()
		return model.TimerSaveResult{}, err
	}
	if result.MarkedSolved {
		_ = a.timerEngine.Select("", "", 0)
		a.selectDefaultTimer()
		if a.timerEngine.State().Key == "" {
			problem := result.Problem
			_ = a.timerEngine.Select(problem.Key, problem.Name, problem.Rating)
		}
		a.touchAndSaveTimerState()
	} else {
		a.scheduleCloudSyncFast()
	}
	a.emitTimerSnapshot()
	a.emitDataRefresh()
	a.timerMu.Unlock()

	if result.MarkedSolved && result.Problem != nil && !wasSolved {
		a.celebrateSolved([]model.SolvedProblemSummary{problemSummary(*result.Problem)}, result.MinutesSaved, "timer")
	}
	return result, nil
}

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
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	if err := a.store.DeleteStudyTopic(id); err != nil {
		return err
	}
	st := a.timerEngine.State()
	if st.Kind == model.TimerKindTopic && st.Key == id {
		a.timerEngine.Reset()
		_ = a.timerEngine.Select("", "", 0)
		a.selectDefaultTimer()
		a.touchAndSaveTimerState()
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
	if kind != model.TimerKindProblem || strings.TrimSpace(refKey) == "" {
		kind = model.TimerKindTopic
	}
	return a.LogRemoteStudySession(model.StudySession{
		Kind: kind, RefKey: refKey, Title: title, Category: category, Color: color,
		StudyDate: studyDate, Minutes: minutes, Notes: notes,
	})
}

func (a *App) LogRemoteStudySession(session model.StudySession) (model.StudySession, error) {
	sess, inserted, err := a.store.RecordStudySession(session)
	if inserted {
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
