package main

import (
	"errors"
	"strings"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func (a *App) GetRoutineDay(date string) (model.RoutineDay, error) {
	return a.store.ReadRoutineDay(date)
}

func (a *App) SaveRoutineGoal(goal model.RoutineGoal, newSubject string) (model.RoutineGoal, error) {
	saved, err := a.store.SaveRoutineGoal(goal, newSubject)
	if err == nil {
		a.emitRoutineChange()
		if goal.Kind == model.RoutineStudy && strings.TrimSpace(newSubject) != "" {
			a.emitDataRefresh()
			a.scheduleCloudSync()
		}
	}
	return saved, err
}

func (a *App) RemoveRoutineGoal(id string) error {
	err := a.store.RemoveRoutineGoal(id)
	if err == nil {
		a.emitRoutineChange()
	}
	return err
}

func (a *App) SetRoutineCheckIn(id, date, action string) error {
	err := a.store.SetRoutineCheckIn(id, date, action)
	if err == nil {
		a.emitRoutineChange()
	}
	return err
}

func (a *App) SetRoutineMinimumDay(date string, enabled bool) error {
	err := a.store.SetRoutineMinimumDay(date, enabled)
	if err == nil {
		a.emitRoutineChange()
	}
	return err
}

func (a *App) emitRoutineChange() {
	a.routineRevision.Add(1)
	a.emitUI("routine:changed")
}

func (a *App) StartRoutineFocus(kind, key string, minutes int) (model.TimerSnapshot, error) {
	a.timerMu.Lock()
	defer a.timerMu.Unlock()
	if key == "" || minutes < 1 || minutes > 300 {
		return model.TimerSnapshot{}, errors.New("choose a focus target and duration")
	}

	now := a.syncedNow()
	current := a.timerEngine.Snapshot(now)
	sameTarget := current.Key == key && current.Kind == kind
	if sameTarget && current.Running {
		return current, nil
	}
	if !sameTarget && (current.Running || current.TotalMs > 0) {
		return model.TimerSnapshot{}, errors.New("save or reset your current timer before starting another goal")
	}

	switch kind {
	case model.TimerKindTopic:
		topic, err := a.store.GetStudyTopic(key)
		if err != nil || topic.Archived {
			return model.TimerSnapshot{}, errors.New("this study subject is unavailable")
		}
		if err := a.timerEngine.SelectTarget(kind, key, topic.Name, topic.Category, topic.Color, 0); err != nil {
			return model.TimerSnapshot{}, err
		}
	case model.TimerKindProblem:
		problem, err := a.store.GetProblem(key)
		if err != nil {
			return model.TimerSnapshot{}, err
		}
		if err := a.timerEngine.Select(key, problem.Name, problem.Rating); err != nil {
			return model.TimerSnapshot{}, err
		}
	default:
		return model.TimerSnapshot{}, errors.New("choose a study subject or problem")
	}
	if current.TotalMs == 0 {
		a.timerEngine.SetLimit(minutes, now)
		a.timerEngine.SetMode("down", now)
	}
	return a.toggleTimerAt(now), nil
}
