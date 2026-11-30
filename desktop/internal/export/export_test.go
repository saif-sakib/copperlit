package export

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestExportAndImportProblemsCSV(t *testing.T) {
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
	res, err := ImportProblemsCSV(store, []byte(csvData), now)
	if err != nil || res.Imported != 2 {
		t.Fatalf("ImportProblemsCSV: res=%+v err=%v", res, err)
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

func TestRestoreStudyOnlyBackupWithLegacySessions(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	const topicID = "topic:algorithms"
	legacy := model.StudySession{
		Kind: model.TimerKindTopic, RefKey: topicID, Title: "Algorithms", StudyDate: "2026-11-27",
		CreatedAt: "2026-11-27T10:00:00Z", Minutes: 15,
	}
	first := legacy
	first.ClientID = "study-1"
	first.CreatedAt = "2026-11-27T11:00:00Z"
	second := first
	second.ClientID = "study-2"
	data, err := json.Marshal(BackupPayload{
		StudyTopics:   []model.StudyTopic{{ID: topicID, Name: "Algorithms", TotalMinutes: 45}},
		StudySessions: []model.StudySession{legacy, first, second},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := ImportJSON(store, data)
	if err != nil || result.Imported != 4 || len(result.Warnings) != 0 {
		t.Fatalf("restore result: %+v, %v", result, err)
	}
	if _, err := ImportJSON(store, data); err != nil {
		t.Fatal(err)
	}
	sessions, err := store.ListStudySessions()
	if err != nil || len(sessions) != 3 {
		t.Fatalf("expected three distinct sessions after reimport, got %d, %v", len(sessions), err)
	}
	topic, err := store.GetStudyTopic(topicID)
	if err != nil || topic.TotalMinutes != 45 {
		t.Fatalf("unexpected restored topic: %+v, %v", topic, err)
	}
}

func TestRoutineBackupRoundTrip(t *testing.T) {
	source, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	const date = "2026-11-28"
	goal, err := source.SaveRoutineGoal(model.RoutineGoal{
		Kind: model.RoutineTask, Title: "Read a chapter", StartDate: date, Weekdays: 127,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetRoutineCheckIn(goal.ID, date, "done"); err != nil {
		t.Fatal(err)
	}
	if err := source.SetRoutineMinimumDay(date, true); err != nil {
		t.Fatal(err)
	}
	backup, err := ExportJSON(source)
	if err != nil {
		t.Fatal(err)
	}
	topics, err := source.ListAllStudyTopics()
	if err != nil {
		t.Fatal(err)
	}
	destination, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer destination.Close()
	first, err := ImportJSON(destination, backup)
	if err != nil || first.Imported != len(topics)+3 || len(first.Warnings) > 0 {
		t.Fatalf("restore failed: %+v, %v", first, err)
	}
	retry, err := ImportJSON(destination, backup)
	if err != nil || retry.Imported != len(topics) {
		t.Fatalf("reimport duplicated records: %+v, %v", retry, err)
	}
	view, err := destination.ReadRoutineDay(date)
	if err != nil || len(view.Items) != 1 || view.Items[0].Progress != 1 || !view.MinimumDay {
		t.Fatalf("plan did not survive the round trip: %+v, %v", view, err)
	}
}

func TestImportJSONLegacySettingsPreservesCelebrations(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	seedCfg, err := store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	seedCfg.GlassPillEnabled = true
	seedCfg.GlassPillPosition = model.PillPosTopLeft
	if _, err := store.SaveSettings(seedCfg); err != nil {
		t.Fatal(err)
	}

	// Legacy backup JSON omits celebrationsEnabled and glassPill settings completely.
	legacyJSON := []byte(`{
  "version": "1.0.0",
  "settings": {
    "handle": "tourist",
    "goalDay": 3,
    "goalWeek": 15,
    "goalStudyMin": 120,
    "soundEnabled": true
  },
  "problems": []
}`)
	res, err := ImportJSON(store, legacyJSON)
	if err != nil || !res.SettingsRestored {
		t.Fatalf("legacy import: res=%+v err=%v", res, err)
	}
	cfg, err := store.GetSettings()
	if err != nil || !cfg.CelebrationsEnabled || !cfg.GlassPillEnabled || cfg.GlassPillPosition != model.PillPosTopLeft || cfg.Handle != "tourist" {
		t.Fatalf("expected CelebrationsEnabled & GlassPill settings preserved for legacy backup, got %+v err=%v", cfg, err)
	}

	// Explicit celebrationsEnabled: false should be honored.
	explicitFalseJSON := []byte(`{
  "version": "1.0.0",
  "settings": {
    "handle": "tourist",
    "goalDay": 3,
    "goalWeek": 15,
    "goalStudyMin": 120,
    "soundEnabled": true,
    "celebrationsEnabled": false
  },
  "problems": []
}`)
	res, err = ImportJSON(store, explicitFalseJSON)
	if err != nil || !res.SettingsRestored {
		t.Fatalf("explicit false import: res=%+v err=%v", res, err)
	}
	cfg, err = store.GetSettings()
	if err != nil || cfg.CelebrationsEnabled {
		t.Fatalf("expected explicit CelebrationsEnabled=false to apply, got %+v err=%v", cfg, err)
	}
}
