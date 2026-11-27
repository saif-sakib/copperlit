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
	if res2.Added != 0 || res2.AutoSolved != 0 || res2.Reverted != 0 || res2.Summary != "Everything already up to date" {
		t.Fatalf("expected idempotent second sync, got %+v", res2)
	}
	if _, err := store.GetProblem("2000#D2"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("automatic sync restored a deleted problem: %v", err)
	}
	if contests.Load() != 1 || catalog.Load() != 1 || history.Load() != 2 {
		t.Fatalf("warm sync should reuse catalogs and reload verdicts: contests=%d problems=%d history=%d", contests.Load(), catalog.Load(), history.Load())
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
