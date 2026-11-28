package planner

import (
	"math"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestShuffleValueDeterministic(t *testing.T) {
	a := ShuffleValue("seed-1|2042#C")
	b := ShuffleValue("seed-1|2042#C")
	c := ShuffleValue("seed-1|2042#D")
	if a != b {
		t.Fatalf("ShuffleValue not deterministic: %v vs %v", a, b)
	}
	if a == c {
		t.Fatalf("ShuffleValue collision for neighboring keys: %v", a)
	}
	if a < 0 || a >= 1 || math.IsNaN(a) {
		t.Fatalf("ShuffleValue out of [0,1): %v", a)
	}
}

func TestPlanDeadlinesNewOnlyVsReplanAll(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.Local)
	cfg := model.DefaultSettings()
	cfg.GoalDay = 2
	cfg.PlanOrder = model.PlanOrderNewest

	problems := []model.Problem{
		{Key: "100#C", Rating: 1500, ContestDate: "2026-11-01", Deadline: "2026-11-28", Status: model.StatusTodo},
		{Key: "100#D", Rating: 1800, ContestDate: "2026-11-01", Deadline: "2026-11-28", Status: model.StatusTodo},
		{Key: "101#C", Rating: 1600, ContestDate: "2026-11-10", Deadline: "", Status: model.StatusDoing},
		{Key: "101#D", Rating: 1900, ContestDate: "2026-11-10", Deadline: "", Status: model.StatusTodo},
		{Key: "99#C", Rating: 1400, ContestDate: "2026-10-20", Deadline: "2026-11-20", Status: model.StatusSolved},
	}

	// new_only: tomorrow (2026-11-28) already has 2 problems booked, so new ones start at 2026-11-29
	updates := PlanDeadlines(problems, cfg, "", ScheduleNew, now)
	if len(updates) != 2 {
		t.Fatalf("expected 2 updates in new_only, got %d: %+v", len(updates), updates)
	}
	if updates["101#C"] != "2026-11-29" || updates["101#D"] != "2026-11-29" {
		t.Fatalf("expected 2026-11-29 for new problems, got %+v", updates)
	}
	if _, touched := updates["99#C"]; touched {
		t.Fatal("solved problem must never be replanned")
	}

	// replan_all: Doing goes first on 2026-11-28 alongside newest contest (101#D), then 100#C/D on 2026-11-29
	replan := PlanDeadlines(problems, cfg, "", ScheduleAll, now)
	if len(replan) != 4 {
		t.Fatalf("expected 4 updates in replan_all, got %d", len(replan))
	}
	if replan["101#C"] != "2026-11-28" || replan["101#D"] != "2026-11-28" {
		t.Fatalf("expected Doing + newest on tomorrow, got %+v", replan)
	}
	if replan["100#C"] != "2026-11-29" || replan["100#D"] != "2026-11-29" {
		t.Fatalf("expected older contest on day+2, got %+v", replan)
	}
}

func TestPlanDeadlinesHardFirst(t *testing.T) {
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.Local)
	cfg := model.DefaultSettings()
	cfg.GoalDay = 1
	cfg.PlanOrder = model.PlanOrderHard

	problems := []model.Problem{
		{Key: "1#C", Rating: 1500, ContestDate: "2026-11-01", Status: model.StatusTodo},
		{Key: "2#D", Rating: 2100, ContestDate: "2026-11-01", Status: model.StatusTodo},
		{Key: "3#C", Rating: 0, ContestDate: "2026-11-01", Status: model.StatusTodo},
	}

	updates := PlanDeadlines(problems, cfg, "", ScheduleAll, now)
	if updates["2#D"] != "2026-11-28" || updates["1#C"] != "2026-11-29" || updates["3#C"] != "2026-11-30" {
		t.Fatalf("unexpected hard-first order (unrated must be last): %+v", updates)
	}
}
