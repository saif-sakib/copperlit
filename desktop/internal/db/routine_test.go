package db

import (
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestRoutineProgressTracksSavedStudyAndSolves(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	const date = "2026-11-28" // Saturday
	const next = "2026-11-29"
	day, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	saveGoal := func(goal model.RoutineGoal, subject string) model.RoutineGoal {
		t.Helper()
		goal.StartDate = date
		out, err := store.SaveRoutineGoal(goal, subject)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	physics := saveGoal(model.RoutineGoal{Kind: model.RoutineStudy, Title: "Physics", Target: 60, Minimum: 15, Weekdays: 127}, "Physics")
	solves := saveGoal(model.RoutineGoal{Kind: model.RoutineSolves, Title: "Solve five", Target: 5, Minimum: 1, Weekdays: 127}, "")
	task := saveGoal(model.RoutineGoal{Kind: model.RoutineTask, Title: "Read a chapter", Weekdays: 1 << time.Saturday}, "")

	if _, err := store.InsertProblemsIgnore([]model.Problem{
		{Key: "2501#A", Name: "Linked problem", Status: model.StatusSolved, SolvedAt: day.Add(30 * time.Minute).UTC().Format(time.RFC3339)},
		{Key: "2501#B", Name: "Older solve", Status: model.StatusSolved, SolvedAt: day.AddDate(0, 0, -1).Format(time.DateOnly)},
	}); err != nil {
		t.Fatal(err)
	}
	specific := saveGoal(model.RoutineGoal{Kind: model.RoutineProblem, RefKey: "2501#A", Title: "Solve A"}, "")
	for _, session := range []model.StudySession{
		{ClientID: "physics-today", Kind: model.TimerKindTopic, RefKey: physics.RefKey, Minutes: 20, StudyDate: date},
		{ClientID: "physics-yesterday", Kind: model.TimerKindTopic, RefKey: physics.RefKey, Minutes: 45, StudyDate: day.AddDate(0, 0, -1).Format(time.DateOnly)},
		{ClientID: "unlinked", Kind: model.TimerKindTopic, Title: "Another subject", Minutes: 90, StudyDate: date},
	} {
		if _, inserted, err := store.RecordStudySession(session); err != nil || !inserted {
			t.Fatalf("record study: inserted=%t, %v", inserted, err)
		}
	}
	if err := store.SetRoutineCheckIn(task.ID, date, "done"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetRoutineCheckIn(specific.ID, date, "done"); err == nil {
		t.Fatal("linked problems must be completed through the problem tracker")
	}
	if err := store.SetRoutineMinimumDay(date, true); err != nil {
		t.Fatal(err)
	}
	plan, err := store.ReadRoutineDay(date)
	if err != nil || !plan.MinimumDay || len(plan.Items) != 4 {
		t.Fatalf("read routine: %+v, %v", plan, err)
	}
	want := map[string][2]int{physics.ID: {20, 15}, solves.ID: {1, 1}, task.ID: {1, 1}, specific.ID: {1, 1}}
	for _, item := range plan.Items {
		if [2]int{item.Progress, item.EffectiveGoal} != want[item.ID] || item.Skipped || item.MissingTarget {
			t.Fatalf("unexpected progress: %+v", item)
		}
	}
	if err := store.SetRoutineCheckIn(physics.ID, date, "skip"); err != nil {
		t.Fatal(err)
	}
	skipped, err := store.ReadRoutineDay(date)
	if err != nil || !skipped.Items[0].Skipped || skipped.Items[0].Progress != 20 {
		t.Fatalf("skip changed logged work: %+v, %v", skipped, err)
	}
	tomorrow, err := store.ReadRoutineDay(next)
	if err != nil || tomorrow.MinimumDay || len(tomorrow.Items) != 2 {
		t.Fatalf("tomorrow's routine: %+v, %v", tomorrow, err)
	}
	for _, item := range tomorrow.Items {
		if item.Progress != 0 || item.Skipped || item.EffectiveGoal != item.Target {
			t.Fatalf("daily check-ins carried over: %+v", item)
		}
	}
}

func TestSaveRoutineGoalRollsBackNewSubjectIfGoalIsMissing(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	before, err := store.ListStudyTopics()
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveRoutineGoal(model.RoutineGoal{
		ID: "missing-goal", Kind: model.RoutineStudy, Title: "Practice physics", Target: 60, StartDate: "2026-11-28",
	}, "Physics")
	if err == nil {
		t.Fatal("editing a missing goal succeeded")
	}
	topics, err := store.ListStudyTopics()
	if err != nil || len(topics) != len(before) {
		t.Fatalf("failed save left a subject: %+v, %v", topics, err)
	}
}
