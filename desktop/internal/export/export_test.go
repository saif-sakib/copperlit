package export

import (
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestExportAndImportSheetsCSV(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	csvData := `Problem,Rating,Contest,Idx,Held On,Do By,Status,Solved On,Time,Source,Tags,Notes,Key
Competitive Fishing,1800,Ed Round 172,C,2024-12-02,2026-11-28,In Progress,,45 m,Codeforces,"greedy, sortings",Try suffix sums,2042#C
Digital String Maximization,1300,Round 991,D,2024-12-05,2026-11-27,Solved,2026-11-26 20:15,30 m,Codeforces,greedy,Done,2050#D
`
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.Local)
	res, err := ImportSheetsCSV(store, []byte(csvData), now)
	if err != nil || res.Imported != 2 {
		t.Fatalf("ImportSheetsCSV: res=%+v err=%v", res, err)
	}

	list, err := store.ListProblems()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListProblems: len=%d err=%v", len(list), err)
	}
	p, err := store.GetProblem("2042#C")
	if err != nil || p.TimeMinutes != 45 || p.Status != model.StatusDoing || len(p.Tags) != 2 {
		t.Fatalf("unexpected imported problem: %+v err=%v", p, err)
	}

	jsonBytes, err := ExportJSON(store)
	if err != nil || len(jsonBytes) == 0 {
		t.Fatalf("ExportJSON failed: err=%v", err)
	}

	// Verify round-trip export & deduplicated session import
	topic, err := store.CreateStudyTopic("Backend Study Go", "Engineering", "#38bdf8")
	if err != nil {
		t.Fatalf("CreateStudyTopic: %v", err)
	}
	_, err = store.AddStudySession(model.StudySession{
		Kind:      model.TimerKindTopic,
		RefKey:    topic.ID,
		Title:     topic.Name,
		Category:  topic.Category,
		Color:     topic.Color,
		StudyDate: "2026-11-27",
		Minutes:   45,
		CreatedAt: "2026-11-27T11:00:00Z",
	})
	if err != nil {
		t.Fatalf("AddStudySession: %v", err)
	}
	fullJSON, err := ExportJSON(store)
	if err != nil {
		t.Fatalf("ExportJSON 2: %v", err)
	}
	store2, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open 2: %v", err)
	}
	defer store2.Close()
	if _, err := ImportJSON(store2, fullJSON); err != nil {
		t.Fatalf("ImportJSON 1: %v", err)
	}
	if _, err := ImportJSON(store2, fullJSON); err != nil {
		t.Fatalf("ImportJSON 2: %v", err)
	}
	sessions, err := store2.ListStudySessions()
	if err != nil || len(sessions) != 1 {
		t.Fatalf("expected exactly 1 deduplicated session after re-import, got %d err=%v", len(sessions), err)
	}
}
