package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/notify"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
	"github.com/wailsapp/wails/v2/pkg/runtime"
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

func (a *App) timerLoop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	pulse := false
	for {
		select {
		case <-a.stopAuto:
			return
		case <-ticker.C:
			justTriggered, snap := a.timerEngine.CheckOvertime(a.syncedNow())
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

func (a *App) GetTimerSnapshot() model.TimerSnapshot {
	return a.timerEngine.Snapshot(a.syncedNow())
}

func (a *App) TimerSelect(key string) (model.TimerSnapshot, error) {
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
	st := a.timerEngine.State()
	if st.Key == "" {
		a.ensureDefaultTimerSelection()
		st = a.timerEngine.State()
		if st.Key == "" {
			return model.TimerSnapshot{}, fmt.Errorf("no study topic or problem selected")
		}
	}
	running, key, nextState := a.timerEngine.Toggle(a.syncedNow())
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
	_ = a.timerEngine.SetMode(mode, a.syncedNow())
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSetLimit(limitMin int) model.TimerSnapshot {
	_ = a.timerEngine.SetLimit(limitMin, a.syncedNow())
	a.touchAndSaveTimerState()
	return a.emitTimerSnapshot()
}

func (a *App) TimerSaveCurrent(markSolved bool) (model.TimerSaveResult, error) {
	now := a.syncedNow()
	cur := a.timerEngine.State()
	allowZero := markSolved && cur.Kind != model.TimerKindTopic
	kind, key, _, _, _, mins, err := a.timerEngine.ConsumeTargetForSave(now, allowZero)
	if err != nil {
		return model.TimerSaveResult{}, err
	}
	today := now.In(time.Local).Format("2006-01-02")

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
