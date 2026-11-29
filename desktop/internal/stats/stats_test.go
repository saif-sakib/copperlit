package stats

import (
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestComputeStreaksWithGraceDay(t *testing.T) {
	today := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local)

	// Solved yesterday and 2 days ago, nothing today yet -> grace keeps streak at 2
	days := map[string]int{
		"2026-11-20": 1,
		"2026-11-21": 1,
		"2026-11-22": 1,
		"2026-11-25": 2,
		"2026-11-26": 1,
	}
	cur, best := ComputeStreaks(days, today)
	if cur != 2 || best != 3 {
		t.Fatalf("got cur=%d best=%d, want cur=2 best=3", cur, best)
	}

	// Add today -> streak grows to 3
	days["2026-11-27"] = 1
	cur, best = ComputeStreaks(days, today)
	if cur != 3 || best != 3 {
		t.Fatalf("got cur=%d best=%d, want cur=3 best=3", cur, best)
	}
}

func TestComputeDashboardStatsAndStudySessions(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.Local) // Friday
	cfg := model.DefaultSettings()
	cfg.GoalDay = 2
	cfg.GoalWeek = 5
	cfg.GoalStudyMin = 120

	problems := []model.Problem{
		{Key: "1#C", Name: "P1", Rating: 1500, Status: model.StatusTodo, Deadline: "2026-11-26"},
		// Legacy 20m recorded on problem before study_sessions, plus 30m session today -> total for P2 stays max(50?, no: AddProblemTime kept TimeMinutes=50)
		{Key: "1#D", Name: "P2", Rating: 1800, Status: model.StatusDoing, Deadline: "2026-11-27", TimeMinutes: 50},
		{Key: "2#C", Name: "P3", Rating: 1400, Status: model.StatusSolved, SolvedAt: "2026-11-27T09:00:00+06:00", TimeMinutes: 40},
		{Key: "2#D", Name: "P4", Rating: 2100, Status: model.StatusSkipped},
	}

	topics := []model.StudyTopic{
		{ID: "topic:backend", Name: "Backend Study", Category: "Engineering", Color: "#38bdf8", TotalMinutes: 90},
	}

	sessions := []model.StudySession{
		// Studied backend yesterday without solving any CF problem -> study streak grows to 2!
		{ID: 1, Kind: model.TimerKindTopic, RefKey: "topic:backend", Title: "Backend Study", Category: "Engineering", Color: "#38bdf8", StudyDate: "2026-11-26", Minutes: 45, CreatedAt: "2026-11-26T20:00:00+06:00"},
		// Today: 45m backend + 30m CF on 1#D (part of its 50m TimeMinutes; should NOT double-count 30+50)
		{ID: 2, Kind: model.TimerKindTopic, RefKey: "topic:backend", Title: "Backend Study", Category: "Engineering", Color: "#38bdf8", StudyDate: "2026-11-27", Minutes: 45, CreatedAt: "2026-11-27T08:00:00+06:00"},
		{ID: 3, Kind: model.TimerKindProblem, RefKey: "1#D", Title: "P2", Category: "Codeforces", Color: "#f59e0b", StudyDate: "2026-11-27", Minutes: 30, CreatedAt: "2026-11-27T11:00:00+06:00"},
	}

	ds := Compute(problems, sessions, topics, cfg, "", now)
	if ds.Pending != 2 || ds.InProgress != 1 || ds.BehindSchedule != 1 || ds.DueToday != 1 || ds.SolvedAllTime != 1 || ds.Skipped != 1 {
		t.Fatalf("unexpected counts: %+v", ds)
	}
	// Total minutes = P2(max(50,30)=50) + P3(40) + Backend(max(90,90)=90) = 180m = 3.0h (not 210m double-counted!)
	if ds.HoursInvested != 3.0 || ds.AvgMinutesPerSolve != 40 || ds.SolvedToday != 1 {
		t.Fatalf("unexpected time/goal stats: hours=%v avg=%d solvedToday=%d", ds.HoursInvested, ds.AvgMinutesPerSolve, ds.SolvedToday)
	}
	if ds.StudiedTodayMin != 75 || ds.StudiedWeekMin != 120 || ds.GoalStudyMin != 120 {
		t.Fatalf("unexpected daily/weekly study mins: today=%d week=%d goal=%d", ds.StudiedTodayMin, ds.StudiedWeekMin, ds.GoalStudyMin)
	}
	// Solve streak is 1 (today only), while Study streak is 2 (yesterday Backend + today Backend/CF)
	if ds.CurrentStreak != 1 || ds.StudyStreak != 2 || ds.BestStudyStreak != 2 {
		t.Fatalf("unexpected streaks: cf=%d study=%d bestStudy=%d", ds.CurrentStreak, ds.StudyStreak, ds.BestStudyStreak)
	}
	if len(ds.TodayBreakdown) != 2 || ds.TodayBreakdown[0].Label != "Backend Study" || ds.TodayBreakdown[0].Minutes != 45 {
		t.Fatalf("unexpected TodayBreakdown: %+v", ds.TodayBreakdown)
	}
	if len(ds.Last14Days) != 14 || ds.Last14Days[13].Count != 1 || ds.Last14Days[13].StudyMinutes != 75 || ds.Last14Days[13].CFMinutes != 30 || ds.Last14Days[13].CustomMinutes != 45 {
		t.Fatalf("unexpected Last14Days[13]: %+v", ds.Last14Days[13])
	}
}

func TestComputeSolveProgress(t *testing.T) {
	now := time.Date(2026, 11, 27, 14, 0, 0, 0, time.Local)
	yesterdayISO := "2026-11-26T18:00:00+06:00"
	todayISO := "2026-11-27T10:00:00+06:00"
	todayISO2 := "2026-11-27T13:30:00+06:00"

	// 1. Solving yesterday's problem does not falsely mark today's goal as just met.
	probs := []model.Problem{
		{Key: "1#C", Status: model.StatusSolved, SolvedAt: todayISO},
		{Key: "1#D", Status: model.StatusSolved, SolvedAt: todayISO},
		{Key: "2#C", Status: model.StatusSolved, SolvedAt: yesterdayISO},
	}
	pYesterday := ComputeSolveProgress(probs, 2, []model.SolvedProblemSummary{
		{Key: "2#C", SolvedAt: yesterdayISO},
	}, now)
	if pYesterday.SolvedToday != 2 || pYesterday.GoalJustMet || pYesterday.CurrentStreak != 2 || pYesterday.SolvedAllTime != 3 {
		t.Fatalf("unexpected yesterday solve progress: %+v", pYesterday)
	}

	// 2. Crossing goalDay today sets GoalJustMet=true.
	pCross := ComputeSolveProgress(probs, 2, []model.SolvedProblemSummary{
		{Key: "1#D", SolvedAt: todayISO},
	}, now)
	if pCross.SolvedToday != 2 || pCross.GoalDay != 2 || !pCross.GoalJustMet || pCross.CurrentStreak != 2 || pCross.SolvedAllTime != 3 {
		t.Fatalf("expected GoalJustMet=true when reaching 2/2 today, got %+v", pCross)
	}

	// 3. Solving a 3rd problem today when goalDay=2 does NOT re-trigger GoalJustMet.
	probsExtra := append(probs, model.Problem{Key: "3#C", Status: model.StatusSolved, SolvedAt: todayISO2})
	pExtra := ComputeSolveProgress(probsExtra, 2, []model.SolvedProblemSummary{
		{Key: "3#C", SolvedAt: todayISO2},
	}, now)
	if pExtra.SolvedToday != 3 || pExtra.GoalJustMet || pExtra.SolvedAllTime != 4 {
		t.Fatalf("expected GoalJustMet=false once already past goal, got %+v", pExtra)
	}
}
