package db

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestProfileDataDirKeepsExistingDatabase(t *testing.T) {
	base := t.TempDir()
	current := filepath.Join(base, "copperlit")
	legacy := filepath.Join(base, "upsolve-tracker")
	if got := profileDataDir(base); got != current {
		t.Fatalf("fresh profile resolved to %q", got)
	}
	store, err := Open(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetMeta("profile-test", "existing"); err != nil {
		_ = store.Close()
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(current, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err = Open(profileDataDir(base))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if got, err := store.GetMeta("profile-test"); err != nil || got != "existing" {
		t.Fatalf("expected existing profile data, got %q, %v", got, err)
	}
	newStore, err := Open(current)
	if err != nil {
		t.Fatal(err)
	}
	defer newStore.Close()
	if got := profileDataDir(base); got != current {
		t.Fatalf("Copperlit profile resolved to %q", got)
	}
}

func TestResolveDataDirOverrides(t *testing.T) {
	legacy := t.TempDir()
	current := t.TempDir()
	t.Setenv("UPSOLVE_DATA_DIR", legacy)
	t.Setenv("COPPERLIT_DATA_DIR", current)
	if got, err := ResolveDataDir(); err != nil || got != current {
		t.Fatalf("expected Copperlit override, got %q, %v", got, err)
	}
	t.Setenv("COPPERLIT_DATA_DIR", "")
	if got, err := ResolveDataDir(); err != nil || got != legacy {
		t.Fatalf("expected legacy override, got %q, %v", got, err)
	}
}

func TestUpgradeMigratesOldHostedPhoneURL(t *testing.T) {
	for _, tc := range []struct{ saved, want string }{
		{model.LegacyCloudPWAURL, model.DefaultCloudPWAURL},
		{"https://example.com/phone/", "https://example.com/phone/"},
	} {
		dir := t.TempDir()
		store, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		cfg := model.DefaultSettings()
		cfg.CloudPWAURL = tc.saved
		if _, err := store.SaveSettings(cfg); err != nil {
			_ = store.Close()
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = reopened.Close() })
		got, err := reopened.GetSettings()
		if err != nil || got.CloudPWAURL != tc.want {
			t.Fatalf("saved URL %q reopened as %q, want %q, error %v", tc.saved, got.CloudPWAURL, tc.want, err)
		}
	}
}

func TestUpgradeRetiresLegacyLANSettings(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := model.DefaultSettings()
	cfg.CloudSyncEnabled = true
	cfg.CloudProvider = model.CloudProviderGoogleDrive
	cfg.CloudDriveFileID = "drive-file"
	if _, err := store.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`ALTER TABLE settings ADD COLUMN remote_enabled INTEGER NOT NULL DEFAULT 1`); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMeta("remote_token", "legacy-token"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var enabled int
	if err := store.db.QueryRow(`SELECT remote_enabled FROM settings WHERE id = 1`).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("legacy listener enabled: %d, error: %v", enabled, err)
	}
	if token, err := store.GetMeta("remote_token"); err != nil || token != "" {
		t.Fatalf("legacy pairing token still present or unreadable, error: %v", err)
	}
	got, err := store.GetSettings()
	if err != nil || !got.CloudSyncEnabled || got.CloudProvider != cfg.CloudProvider || got.CloudDriveFileID != cfg.CloudDriveFileID {
		t.Fatalf("Google Drive sync settings changed: %+v, error: %v", got, err)
	}
}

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
	if cfg.GoalDay != 2 || cfg.PlanOrder != model.PlanOrderNewest || cfg.UIZoom != 1.0 ||
		cfg.CloudPWAURL != model.DefaultCloudPWAURL || !cfg.CelebrationsEnabled ||
		cfg.GlassPillEnabled || cfg.GlassPillPosition != model.PillPosTopCenter {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cfg.Handle = "tourist"
	cfg.GoalDay = 3
	cfg.UIZoom = 1.3
	cfg.TrayClickAction = model.TrayClickToggleTimer
	cfg.GlassPillEnabled = true
	cfg.GlassPillPosition = model.PillPosTopRight
	savedCfg, err := store.SaveSettings(cfg)
	if err != nil || savedCfg.Handle != "tourist" || savedCfg.GoalDay != 3 || savedCfg.UIZoom != 1.3 ||
		savedCfg.TrayClickAction != model.TrayClickToggleTimer || !savedCfg.GlassPillEnabled ||
		savedCfg.GlassPillPosition != model.PillPosTopRight {
		t.Fatalf("SaveSettings failed: %+v, err=%v", savedCfg, err)
	}
	reloadedCfg, err := store.GetSettings()
	if err != nil || !reloadedCfg.GlassPillEnabled || reloadedCfg.GlassPillPosition != model.PillPosTopRight {
		t.Fatalf("reloaded GlassPill settings mismatch: %+v, err=%v", reloadedCfg, err)
	}

	cfg.GlassPillPosition = "invalid_pos"
	normalizedCfg, err := store.SaveSettings(cfg)
	if err != nil || normalizedCfg.GlassPillPosition != model.PillPosTopCenter {
		t.Fatalf("expected invalid GlassPillPosition normalized to top_center, got %+v err=%v", normalizedCfg, err)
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

func TestRecordStudySessionRetryAndRollback(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	const key = "2042#C"
	if _, err := store.InsertProblemsIgnore([]model.Problem{{Key: key, Name: "Test problem"}}); err != nil {
		t.Fatal(err)
	}
	session := model.StudySession{ClientID: "phone-1", Kind: model.TimerKindProblem, RefKey: key, Minutes: 25, StudyDate: "2026-02-30"}
	if _, _, err := store.RecordStudySession(session); err == nil {
		t.Fatal("invalid date should fail")
	}
	problem, err := store.GetProblem(key)
	if err != nil || problem.TimeMinutes != 0 {
		t.Fatalf("failed save changed problem: %+v, %v", problem, err)
	}
	session.StudyDate = "2026-02-28"
	logged, inserted, err := store.RecordStudySession(session)
	if err != nil || !inserted || logged.Title != problem.Name {
		t.Fatalf("first submission: %+v, %t, %v", logged, inserted, err)
	}
	retry, inserted, err := store.RecordStudySession(session)
	if err != nil || inserted || retry.ID != logged.ID {
		t.Fatalf("retry should return the first session: %+v, %t, %v", retry, inserted, err)
	}
	problem, err = store.GetProblem(key)
	if err != nil || problem.TimeMinutes != 25 {
		t.Fatalf("retry changed total: %+v, %v", problem, err)
	}
	if err := store.DeleteStudySession(logged.ID); err != nil {
		t.Fatal(err)
	}
	if _, inserted, err := store.RecordStudySession(session); err != nil || inserted {
		t.Fatalf("a delayed retry restored a deleted session: %t, %v", inserted, err)
	}
	problem, err = store.GetProblem(key)
	if err != nil || problem.TimeMinutes != 0 {
		t.Fatalf("deletion did not restore original total: %+v, %v", problem, err)
	}
}

func TestSaveTimerStudyCommitsSessionAndReset(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	topic, err := store.CreateStudyTopic("Algorithms", "", "")
	if err != nil {
		t.Fatal(err)
	}
	startedAt := int64(1234000)
	before := model.TimerState{Kind: model.TimerKindTopic, Key: topic.ID, Mode: "up", StartedAt: &startedAt, Rev: 1}
	if err := store.SaveTimerState(&before); err != nil {
		t.Fatal(err)
	}
	reset := before
	reset.StartedAt, reset.Rev = nil, 2
	if _, err := store.SaveTimerStudy(reset, 21, false, "invalid date"); err == nil {
		t.Fatal("invalid date should fail")
	}
	state, err := store.GetTimerState()
	if err != nil || !reflect.DeepEqual(state, &before) {
		t.Fatalf("failed save changed persisted timer: %+v, %v", state, err)
	}
	result, err := store.SaveTimerStudy(reset, 21, false, "2026-11-28")
	if err != nil || result.TotalMinutes != 21 || result.Session == nil || result.Session.Minutes != 21 {
		t.Fatalf("successful save: %+v, %v", result, err)
	}
	state, err = store.GetTimerState()
	if err != nil || !reflect.DeepEqual(state, &reset) {
		t.Fatalf("reset timer was not committed: %+v, %v", state, err)
	}
}

func TestCloudMergeRejectsStaleLocalVersion(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	before, err := store.ChangeVersion()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateStudyTopic("Local edit", "", ""); err != nil {
		t.Fatal(err)
	}
	merge := CloudMerge{EntitiesChanged: true, Topics: []model.StudyTopic{{ID: "remote", Name: "Remote"}}}
	current, applied, err := store.ApplyCloudMerge(before, merge)
	if err != nil || applied || current == before {
		t.Fatalf("stale merge: applied=%t, err=%v", applied, err)
	}
	if _, err := store.GetStudyTopic("remote"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("stale snapshot modified DB: %v", err)
	}
	if _, applied, err := store.ApplyCloudMerge(current, merge); err != nil || !applied {
		t.Fatalf("current merge: applied=%t, err=%v", applied, err)
	}
}

func TestSettingsCelebrationsEnabledRoundTrip(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cfg, err := store.GetSettings()
	if err != nil || !cfg.CelebrationsEnabled {
		t.Fatalf("expected CelebrationsEnabled=true by default, got %+v, err=%v", cfg, err)
	}

	cfg.CelebrationsEnabled = false
	saved, err := store.SaveSettings(cfg)
	if err != nil || saved.CelebrationsEnabled {
		t.Fatalf("expected CelebrationsEnabled=false saved, got %+v, err=%v", saved, err)
	}
	loaded, err := store.GetSettings()
	if err != nil || loaded.CelebrationsEnabled {
		t.Fatalf("expected CelebrationsEnabled=false loaded, got %+v, err=%v", loaded, err)
	}

	loaded.CelebrationsEnabled = true
	saved, err = store.SaveSettings(loaded)
	if err != nil || !saved.CelebrationsEnabled {
		t.Fatalf("expected CelebrationsEnabled=true restored, got %+v, err=%v", saved, err)
	}
}

func TestUpgradeDropsLegacyVjudgeColumnAndMeta(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`ALTER TABLE settings ADD COLUMN import_vjudge INTEGER NOT NULL DEFAULT 1`); err != nil {
		_ = store.Close()
		t.Fatalf("seed legacy column: %v", err)
	}
	if err := store.SetMeta("vjudge_user", "old_handle"); err != nil {
		_ = store.Close()
		t.Fatalf("seed legacy meta: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen after migration: %v", err)
	}
	defer reopened.Close()

	if reopened.hasColumn("settings", "import_vjudge") {
		t.Fatal("expected legacy import_vjudge column dropped on migrate")
	}
	if val, err := reopened.GetMeta("vjudge_user"); err != nil || val != "" {
		t.Fatalf("expected legacy vjudge_user meta removed, got %q err=%v", val, err)
	}
	cfg, err := reopened.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings after drop: %v", err)
	}
	cfg.GoalDay = 4
	if saved, err := reopened.SaveSettings(cfg); err != nil || saved.GoalDay != 4 {
		t.Fatalf("SaveSettings after drop: %+v err=%v", saved, err)
	}
}
