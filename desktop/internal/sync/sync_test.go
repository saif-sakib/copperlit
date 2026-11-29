package sync

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/codeforces"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
)

func TestSyncTwoWayReconciliation(t *testing.T) {
	startSec := time.Date(2025, 3, 1, 14, 0, 0, 0, time.Local).Unix()
	acSec := time.Date(2025, 3, 5, 18, 0, 0, 0, time.Local).Unix()
	var contests, catalog, history atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/contest.list":
			contests.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "OK",
				"result": []codeforces.Contest{
					{ID: 2000, Name: "Codeforces Round 960 (Div. 2)", Phase: "FINISHED", StartTimeSeconds: startSec},
					{ID: 1999, Name: "Codeforces Round 960 (Div. 1)", Phase: "FINISHED", StartTimeSeconds: startSec},
				},
			})
		case "/api/problemset.problems":
			catalog.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "OK",
				"result": map[string]any{
					"problems": []codeforces.Problem{
						{ContestID: 2000, Index: "C", Name: "Mad MAD Sum", Rating: 1500, Tags: []string{"greedy"}},
						{ContestID: 2000, Index: "D", Name: "Grid Puzzle", Rating: 1800, Tags: []string{"dp"}},
						{ContestID: 2000, Index: "C1", Name: "Sibling Problem", Rating: 1700, Tags: []string{"math"}},
						{ContestID: 2000, Index: "C2", Name: "Dropped Problem", Rating: 1900, Tags: []string{"graphs"}},
						{ContestID: 2000, Index: "D1", Name: "Active Problem", Rating: 2000, Tags: []string{"trees"}},
						{ContestID: 2000, Index: "D2", Name: "Removed by user", Rating: 2000},
					},
				},
			})
		case "/api/user.status":
			history.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "OK",
				"result": []codeforces.Submission{
					// 2000#C is NOT solved (WA only)
					{ID: 1, ContestID: 2000, CreationTimeSeconds: acSec, Problem: codeforces.Problem{ContestID: 2000, Index: "C", Name: "Mad MAD Sum"}, Verdict: "WRONG_ANSWER"},
					// 2000#D IS solved (OK)
					{ID: 2, ContestID: 2000, CreationTimeSeconds: acSec, Problem: codeforces.Problem{ContestID: 2000, Index: "D", Name: "Grid Puzzle"}, Verdict: "OK"},
					// Sibling problem solved in Div. 1 (contest 1999) matches 2000#C1 by name + adjacent contest
					{ID: 3, ContestID: 1999, CreationTimeSeconds: acSec, Problem: codeforces.Problem{ContestID: 1999, Index: "A", Name: "Sibling Problem"}, Verdict: "OK"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	cfg, _ := store.GetSettings()
	cfg.Handle = "tester"
	cfg.TrackFrom = "2025-01-01"
	cfg.AutoSolve = true
	if _, err := store.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	seed := []model.Problem{
		// Falsely marked Solved in DB -> should revert to Todo + get scheduled
		{Key: "2000#C", ContestID: 2000, Index: "C", Name: "Problem 2000C", Status: model.StatusSolved, SolvedAt: "2025-03-04T10:00:00Z", Source: "Codeforces"},
		// Todo in DB, OK on CF -> should flip to Solved
		{Key: "2000#D", ContestID: 2000, Index: "D", Name: "Grid Puzzle", Rating: 1800, Status: model.StatusTodo, Source: "Codeforces"},
		// Solved via paired Div. 1 contest -> must stay Solved
		{Key: "2000#C1", ContestID: 2000, Index: "C1", Name: "Sibling Problem", Rating: 1700, Status: model.StatusSolved, SolvedAt: "2025-03-05T18:00:00Z", Source: "Codeforces"},
		// Skipped / In Progress not solved on CF -> must preserve status
		{Key: "2000#C2", ContestID: 2000, Index: "C2", Name: "Dropped Problem", Rating: 1900, Status: model.StatusSkipped, Source: "Codeforces"},
		{Key: "2000#D1", ContestID: 2000, Index: "D1", Name: "Active Problem", Rating: 2000, Status: model.StatusDoing, Source: "Codeforces"},
		{Key: "2000#D2", ContestID: 2000, Index: "D2", Name: "Removed by user", Status: model.StatusTodo},
	}
	if _, err := store.InsertProblemsIgnore(seed); err != nil {
		t.Fatalf("InsertProblemsIgnore: %v", err)
	}
	if err := store.DeleteProblem("2000#D2"); err != nil {
		t.Fatal(err)
	}

	cf := &codeforces.Client{BaseURL: srv.URL, HTTP: srv.Client()}
	svc := NewService(store, cf, nil)

	res, err := svc.SyncNow(nil)
	if err != nil {
		t.Fatalf("SyncNow #1: %v", err)
	}
	if res.Reverted != 1 || res.AutoSolved != 1 {
		t.Fatalf("unexpected reconciliation counts: %+v", res)
	}
	if len(res.AutoSolvedProblems) != 1 || res.AutoSolvedProblems[0].Key != "2000#D" {
		t.Fatalf("expected AutoSolvedProblems=[2000#D], got %+v", res.AutoSolvedProblems)
	}

	pC, _ := store.GetProblem("2000#C")
	if pC.Status != model.StatusTodo || pC.SolvedAt != "" || pC.Deadline == "" || pC.Name != "Mad MAD Sum" || pC.Rating != 1500 {
		t.Fatalf("2000#C was not reverted/refreshed properly: %+v", pC)
	}
	pD, _ := store.GetProblem("2000#D")
	if pD.Status != model.StatusSolved || pD.SolvedAt == "" {
		t.Fatalf("2000#D was not auto-solved: %+v", pD)
	}
	pC1, _ := store.GetProblem("2000#C1")
	if pC1.Status != model.StatusSolved {
		t.Fatalf("sibling contest problem 2000#C1 should stay Solved: %+v", pC1)
	}
	pC2, _ := store.GetProblem("2000#C2")
	if pC2.Status != model.StatusSkipped {
		t.Fatalf("2000#C2 should remain Skipped: %+v", pC2)
	}
	pD1, _ := store.GetProblem("2000#D1")
	if pD1.Status != model.StatusDoing {
		t.Fatalf("2000#D1 should remain In Progress: %+v", pD1)
	}

	// Second sync should be completely idempotent
	res2, err := svc.SyncNow(nil)
	if err != nil {
		t.Fatalf("SyncNow #2: %v", err)
	}
	if res2.Added != 0 || res2.AutoSolved != 0 || res2.Reverted != 0 || res2.Summary != "Everything already up to date" || len(res2.AutoSolvedProblems) != 0 {
		t.Fatalf("expected idempotent second sync, got %+v", res2)
	}
	if _, err := store.GetProblem("2000#D2"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("automatic sync restored a deleted problem: %v", err)
	}
	if contests.Load() != 1 || catalog.Load() != 1 || history.Load() != 2 {
		t.Fatalf("warm sync should reuse catalogs and reload verdicts: contests=%d problems=%d history=%d", contests.Load(), catalog.Load(), history.Load())
	}
}

func TestSyncRefillsTomorrowWhenReplannedProblemsWereAlreadySolved(t *testing.T) {
	now := time.Now()
	date := func(days int) string { return now.AddDate(0, 0, days).Format("2006-01-02") }
	responses := map[string]any{
		"/api/contest.list":        []codeforces.Contest{},
		"/api/problemset.problems": map[string]any{"problems": []codeforces.Problem{}},
		"/api/user.status": []codeforces.Submission{
			{ID: 1, CreationTimeSeconds: now.AddDate(0, 0, -1).Unix(), Verdict: "OK",
				Problem: codeforces.Problem{ContestID: 2000, Index: "C"}},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if response, ok := responses[r.URL.Path]; ok {
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "OK", "result": response})
		} else {
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg := model.DefaultSettings()
	cfg.Handle, cfg.GoalDay, cfg.PlanOrder = "tester", 1, model.PlanOrderEasy
	if _, err := store.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	problems := []model.Problem{
		{Key: "2000#C", ContestID: 2000, Index: "C", Rating: 1200, Status: model.StatusTodo},
		{Key: "2000#D", ContestID: 2000, Index: "D", Rating: 1400, Status: model.StatusTodo},
		{Key: "2001#C", ContestID: 2001, Index: "C", Rating: 1600, Status: model.StatusTodo},
	}
	if _, err := store.InsertProblemsIgnore(problems); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ScheduleDeadlines(cfg, "", planner.ScheduleAll, now); err != nil {
		t.Fatal(err)
	}
	pending, err := store.GetProblem("2000#D")
	if err != nil || pending.Deadline != date(2) || !pending.DeadlineAuto {
		t.Fatalf("expected second problem on day two before sync, got %+v, %v", pending, err)
	}
	if _, err := store.UpdateProblemDetails("2001#C", "Pinned for later", date(8), 0, ""); err != nil {
		t.Fatal(err)
	}

	svc := NewService(store, &codeforces.Client{BaseURL: srv.URL, HTTP: srv.Client()}, nil)
	res, err := svc.SyncNow(nil)
	if err != nil || res.AutoSolved != 1 || res.Scheduled != 1 {
		t.Fatalf("expected one solve and one deadline refill, got %+v, %v", res, err)
	}
	solved, err := store.GetProblem("2000#C")
	if err != nil || solved.Status != model.StatusSolved || solved.Deadline != date(1) {
		t.Fatalf("expected sync to keep the solved row's date, got %+v, %v", solved, err)
	}
	pending, err = store.GetProblem("2000#D")
	if err != nil || pending.Deadline != date(1) || !pending.DeadlineAuto {
		t.Fatalf("expected first pending problem tomorrow, got %+v, %v", pending, err)
	}
	pinned, err := store.GetProblem("2001#C")
	if err != nil || pinned.Deadline != date(8) || pinned.DeadlineAuto || pinned.Notes != "Pinned for later" {
		t.Fatalf("manual deadline should remain in place, got %+v, %v", pinned, err)
	}
	if next, err := svc.SyncNow(nil); err != nil || next.Scheduled != 0 {
		t.Fatalf("expected no deadline changes on retry, got %+v, %v", next, err)
	}
}

func TestSiblingMatchingRequiresOppositeDivisionsOfSameRound(t *testing.T) {
	contests := map[int]codeforces.Contest{
		2000: {Name: "Codeforces Round 960 (Div. 2)"},
		1999: {Name: "Codeforces Round 960 (Div. 1)"},
		2001: {Name: "Codeforces Round 961 (Div. 1)"},
	}
	row := model.Problem{Key: "2000#C", ContestID: 2000, Name: "Same Title"}
	acceptedByName := map[string][]acEntry{"same title": {{contestID: 2001, ts: 100}}}
	if _, found := lookupCFAC(row, nil, acceptedByName, siblingContests(contests)); found {
		t.Fatal("a nearby unrelated round matched the same title")
	}
}

func TestSyncAutoSolvedExcludesTimestampBackfill(t *testing.T) {
	acSec := time.Date(2025, 3, 5, 18, 0, 0, 0, time.Local).Unix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/contest.list":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "OK", "result": []codeforces.Contest{}})
		case "/api/problemset.problems":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "OK",
				"result": map[string]any{
					"problems": []codeforces.Problem{
						{ContestID: 2000, Index: "C", Name: "Already Solved Backfill", Rating: 1500},
						{ContestID: 2000, Index: "D", Name: "Fresh Solve", Rating: 1800},
					},
				},
			})
		case "/api/user.status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "OK",
				"result": []codeforces.Submission{
					{ID: 1, ContestID: 2000, CreationTimeSeconds: acSec, Problem: codeforces.Problem{ContestID: 2000, Index: "C", Name: "Already Solved Backfill"}, Verdict: "OK"},
					{ID: 2, ContestID: 2000, CreationTimeSeconds: acSec, Problem: codeforces.Problem{ContestID: 2000, Index: "D", Name: "Fresh Solve"}, Verdict: "OK"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cfg, _ := store.GetSettings()
	cfg.Handle = "tester"
	cfg.AutoSolve = true
	if _, err := store.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}

	seed := []model.Problem{
		{Key: "2000#C", ContestID: 2000, Index: "C", Name: "Already Solved Backfill", Status: model.StatusSolved, SolvedAt: ""},
		{Key: "2000#D", ContestID: 2000, Index: "D", Name: "Fresh Solve", Status: model.StatusTodo},
	}
	if _, err := store.InsertProblemsIgnore(seed); err != nil {
		t.Fatal(err)
	}

	svc := NewService(store, &codeforces.Client{BaseURL: srv.URL, HTTP: srv.Client()}, nil)
	res, err := svc.SyncNow(nil)
	if err != nil {
		t.Fatalf("SyncNow: %v", err)
	}
	if res.AutoSolved != 2 {
		t.Fatalf("expected AutoSolved=2 (1 backfill + 1 fresh), got %d", res.AutoSolved)
	}
	if len(res.AutoSolvedProblems) != 1 || res.AutoSolvedProblems[0].Key != "2000#D" {
		t.Fatalf("expected only fresh solve 2000#D in AutoSolvedProblems, got %+v", res.AutoSolvedProblems)
	}
}
