package db

import (
	"testing"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestStoreCRUDAndTimerState(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	cfg, err := store.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if cfg.GoalDay != 2 || cfg.PlanOrder != model.PlanOrderNewest || cfg.UIZoom != 1.0 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cfg.Handle = "tourist"
	cfg.GoalDay = 3
	cfg.UIZoom = 1.3
	cfg.TrayClickAction = model.TrayClickToggleTimer
	cfg.RemoteEnabled = true
	cfg.RemotePort = 19000
	savedCfg, err := store.SaveSettings(cfg)
	if err != nil || savedCfg.Handle != "tourist" || savedCfg.GoalDay != 3 || savedCfg.UIZoom != 1.3 ||
		savedCfg.TrayClickAction != model.TrayClickToggleTimer || !savedCfg.RemoteEnabled || savedCfg.RemotePort != 19000 {
		t.Fatalf("SaveSettings failed: %+v, err=%v", savedCfg, err)
	}

	// Zoom clamping
	cfg.UIZoom = 0.2
	savedLow, err := store.SaveSettings(cfg)
	if err != nil || savedLow.UIZoom != 0.75 {
		t.Fatalf("expected zoom clamped to 0.75, got %v err=%v", savedLow.UIZoom, err)
	}
	cfg.UIZoom = 3.0
	savedHigh, err := store.SaveSettings(cfg)
	if err != nil || savedHigh.UIZoom != 1.75 {
		t.Fatalf("expected zoom clamped to 1.75, got %v err=%v", savedHigh.UIZoom, err)
	}

	p := model.Problem{
		Key:         "2042#C",
		ContestID:   2042,
		Index:       "C",
		Name:        "Competitive Fishing",
		Rating:      1800,
		ContestName: "Educational Codeforces Round 172 (Rated for Div. 2)",
		ContestDate: "2024-12-02",
		Status:      model.StatusTodo,
		Source:      "Codeforces",
		Tags:        []string{"greedy", "sortings"},
	}
	n, err := store.InsertProblemsIgnore([]model.Problem{p})
	if err != nil || n != 1 {
		t.Fatalf("InsertProblemsIgnore: n=%d err=%v", n, err)
	}
	// Duplicate insert ignored
	n2, err := store.InsertProblemsIgnore([]model.Problem{p})
	if err != nil || n2 != 0 {
		t.Fatalf("expected duplicate ignored, got n=%d err=%v", n2, err)
	}

	// Add time additively and mark solved
	updated, err := store.AddProblemTime("2042#C", 25, false)
	if err != nil || updated.TimeMinutes != 25 || updated.Status != model.StatusTodo {
		t.Fatalf("AddProblemTime(25, false): %+v err=%v", updated, err)
	}
	updated, err = store.AddProblemTime("2042#C", 15, true)
	if err != nil || updated.TimeMinutes != 40 || updated.Status != model.StatusSolved || updated.SolvedAt == "" {
		t.Fatalf("AddProblemTime(15, true): %+v err=%v", updated, err)
	}

	// Changing away from Solved clears SolvedAt
	updated, err = store.SetProblemStatus("2042#C", model.StatusDoing)
	if err != nil || updated.SolvedAt != "" {
		t.Fatalf("expected SolvedAt cleared, got %+v err=%v", updated, err)
	}

	// Timer state roundtrip
	nowMs := int64(1700000000000)
	if err := store.SaveTimerState(&model.TimerState{
		Key:       "2042#C",
		ElapsedMs: 12000,
		StartedAt: &nowMs,
		Mode:      "down",
		LimitMin:  30,
	}); err != nil {
		t.Fatalf("SaveTimerState: %v", err)
	}
	gotTimer, err := store.GetTimerState()
	if err != nil || gotTimer == nil || gotTimer.Key != "2042#C" || gotTimer.LimitMin != 30 {
		t.Fatalf("GetTimerState: %+v err=%v", gotTimer, err)
	}
	if err := store.ClearTimerState(); err != nil {
		t.Fatalf("ClearTimerState: %v", err)
	}
	gotTimer, _ = store.GetTimerState()
	if gotTimer != nil {
		t.Fatalf("expected nil timer after clear, got %+v", gotTimer)
	}

	// Study topics seeded once and CRUD + session deletion syncs totals
	topics, err := store.ListStudyTopics()
	if err != nil || len(topics) < 3 {
		t.Fatalf("expected seeded starter topics, got %+v err=%v", topics, err)
	}
	customTopic, err := store.CreateStudyTopic("Distributed Systems", "Engineering", "#ec4899")
	if err != nil || customTopic.Name != "Distributed Systems" {
		t.Fatalf("CreateStudyTopic: %+v err=%v", customTopic, err)
	}
	updatedTopic, err := store.AddStudyTopicTime(customTopic.ID, 50)
	if err != nil || updatedTopic.TotalMinutes != 50 {
		t.Fatalf("AddStudyTopicTime: %+v err=%v", updatedTopic, err)
	}
	sess, err := store.AddStudySession(model.StudySession{
		Kind:      model.TimerKindTopic,
		RefKey:    customTopic.ID,
		Title:     customTopic.Name,
		Category:  customTopic.Category,
		Color:     customTopic.Color,
		StudyDate: "2026-11-27",
		Minutes:   50,
		Notes:     "Raft consensus notes",
	})
	if err != nil || sess.ID == 0 || sess.Minutes != 50 {
		t.Fatalf("AddStudySession: %+v err=%v", sess, err)
	}
	recent, err := store.ListRecentStudySessions(5)
	if err != nil || len(recent) != 1 || recent[0].Notes != "Raft consensus notes" {
		t.Fatalf("ListRecentStudySessions: %+v err=%v", recent, err)
	}
	if err := store.DeleteStudySession(sess.ID); err != nil {
		t.Fatalf("DeleteStudySession: %v", err)
	}
	afterDelTopic, err := store.GetStudyTopic(customTopic.ID)
	if err != nil || afterDelTopic.TotalMinutes != 0 {
		t.Fatalf("expected topic minutes decremented to 0, got %+v err=%v", afterDelTopic, err)
	}
	if err := store.DeleteStudyTopic(customTopic.ID); err != nil {
		t.Fatalf("DeleteStudyTopic: %v", err)
	}

	// Verify sync client_id generation, idempotency, tombstones, and atomic apply
	idSess := model.StudySession{
		ClientID:  "phone-1234",
		Kind:      model.TimerKindTopic,
		RefKey:    "topic:backend",
		Title:     "Backend Study",
		Category:  "Engineering",
		Color:     "#38bdf8",
		StudyDate: "2026-11-27",
		Minutes:   35,
	}
	s1, inserted1, err := store.InsertStudySessionIfAbsent(idSess)
	if err != nil || !inserted1 || s1.ClientID != "phone-1234" {
		t.Fatalf("InsertStudySessionIfAbsent #1: inserted=%v s=%+v err=%v", inserted1, s1, err)
	}
	s2, inserted2, err := store.InsertStudySessionIfAbsent(idSess)
	if err != nil || inserted2 || s2.ID != s1.ID {
		t.Fatalf("InsertStudySessionIfAbsent #2 should dedup: inserted=%v s=%+v err=%v", inserted2, s2, err)
	}
	delOK, err := store.DeleteStudySessionByClientID("phone-1234")
	if err != nil || !delOK {
		t.Fatalf("DeleteStudySessionByClientID: ok=%v err=%v", delOK, err)
	}
	tombstones, err := store.ListTombstones()
	if err != nil {
		t.Fatalf("ListTombstones: %v", err)
	}
	foundSessTomb := false
	foundTopicTomb := false
	for _, tb := range tombstones {
		if tb.EntityType == "session" && tb.EntityKey == "phone-1234" {
			foundSessTomb = true
		}
		if tb.EntityType == "topic" && tb.EntityKey == customTopic.ID {
			foundTopicTomb = true
		}
	}
	if !foundSessTomb || !foundTopicTomb {
		t.Fatalf("expected session and topic tombstones, got %+v", tombstones)
	}
	if err := store.ApplyMergedSyncState(
		[]model.Problem{p},
		[]model.StudyTopic{
			{ID: "topic:synced", Name: "Synced Topic", Category: "General", Color: "#22c55e", TotalMinutes: 20},
		},
		[]model.StudySession{
			{ClientID: "cloud-sess-1", Kind: model.TimerKindTopic, RefKey: "topic:synced", Title: "Synced Topic", Category: "General", Color: "#22c55e", StudyDate: "2026-11-27", Minutes: 20},
		},
		tombstones,
	); err != nil {
		t.Fatalf("ApplyMergedSyncState: %v", err)
	}
	gotSyncedTopic, err := store.GetStudyTopic("topic:synced")
	if err != nil || gotSyncedTopic.TotalMinutes != 20 {
		t.Fatalf("expected synced topic, got %+v err=%v", gotSyncedTopic, err)
	}
}
