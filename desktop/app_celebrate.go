package main

import (
	"fmt"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/notify"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/stats"
)

func problemSummary(p model.Problem) model.SolvedProblemSummary {
	return model.SolvedProblemSummary{
		Key:         p.Key,
		Name:        p.Name,
		Rating:      p.Rating,
		TimeMinutes: p.TimeMinutes,
		SolvedAt:    p.SolvedAt,
	}
}

func (a *App) celebrateSolved(solved []model.SolvedProblemSummary, minutesSaved int, source string) {
	if len(solved) == 0 {
		return
	}
	cfg, err := a.store.GetSettings()
	if err != nil {
		cfg = model.DefaultSettings()
	}
	if !cfg.CelebrationsEnabled {
		return
	}

	problems, _ := a.store.ListProblems()
	prog := stats.ComputeSolveProgress(problems, cfg.GoalDay, solved, a.syncedNow())

	event := model.SolveCelebration{
		Problems:      solved,
		MinutesSaved:  minutesSaved,
		SolvedToday:   prog.SolvedToday,
		GoalDay:       prog.GoalDay,
		GoalJustMet:   prog.GoalJustMet,
		CurrentStreak: prog.CurrentStreak,
		SolvedAllTime: prog.SolvedAllTime,
		Source:        source,
	}
	a.emitUI("problem:solved", event)

	if a.isWindowHidden() {
		if cfg.NotificationsEnabled {
			title, body := formatHiddenSolveNotification(event)
			notify.Send(title, body)
		}
		if cfg.SoundEnabled {
			notify.PlaySound(notify.SoundSolve)
		}
	}
}

func formatHiddenSolveNotification(ev model.SolveCelebration) (string, string) {
	title := "Solved! 🎉"
	if ev.GoalJustMet {
		title = "Daily Goal Reached! 🏆"
	} else if len(ev.Problems) > 1 {
		title = fmt.Sprintf("%d Problems Solved! 🎉", len(ev.Problems))
	}

	lead := ev.Problems[0]
	label := lead.Name
	if label == "" {
		label = lead.Key
	}
	if lead.Rating > 0 {
		label = fmt.Sprintf("%s (%d)", label, lead.Rating)
	}
	if len(ev.Problems) > 1 {
		return title, fmt.Sprintf("%s +%d more · Today %d/%d", label, len(ev.Problems)-1, ev.SolvedToday, ev.GoalDay)
	}
	return title, fmt.Sprintf("%s · Today %d/%d", label, ev.SolvedToday, ev.GoalDay)
}
