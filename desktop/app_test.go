package main

import (
	"net"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/remote"
)

func TestSaveSettingsPreservesCloudAndRemoteConfig(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	cfg, err := store.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.CloudSyncEnabled = true
	cfg.CloudGistID = "gist_abc123"
	cfg.CloudPWAURL = "https://example.github.io/upsolve_tracker/"
	cfg.RemoteEnabled = true
	cfg.RemotePort = 19000
	if _, err := store.SaveSettings(cfg); err != nil {
		t.Fatalf("seed SaveSettings: %v", err)
	}

	app := NewApp(store, nil)
	defer func() {
		app.stopOnce.Do(func() { close(app.stopAuto) })
		app.stopCloudDebounce()
	}()

	// Simulate frontend saving UI zoom with stale Cloud/LAN fields
	stale, _ := store.GetSettings()
	stale.UIZoom = 1.25
	stale.CloudSyncEnabled = false
	stale.CloudGistID = ""
	stale.CloudPWAURL = ""
	stale.RemoteEnabled = false
	stale.RemotePort = 18421

	saved, err := app.SaveSettings(stale)
	if err != nil {
		t.Fatalf("app.SaveSettings: %v", err)
	}
	if !saved.CloudSyncEnabled || saved.CloudGistID != "gist_abc123" || saved.CloudPWAURL != "https://example.github.io/upsolve_tracker/" {
		t.Fatalf("expected CloudSync fields preserved, got %+v", saved)
	}
	if !saved.RemoteEnabled || saved.RemotePort != 19000 {
		t.Fatalf("expected Remote fields preserved, got %+v", saved)
	}
	if saved.UIZoom != 1.25 {
		t.Fatalf("expected UIZoom=1.25 applied, got %v", saved.UIZoom)
	}
}

func TestQuitAppMarksQuittingAndAllowsBeforeClose(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	cfg, err := store.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.MinimizeToTray = true
	if _, err := store.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	app := NewApp(store, nil)
	app.QuitApp()
	app.QuitApp()

	if !app.isQuitting() {
		t.Fatal("expected QuitApp to set quitting=true")
	}
	if app.beforeClose(nil) {
		t.Fatal("expected beforeClose to return false once quitting=true even with MinimizeToTray=true")
	}
}

func TestOfflineSolveAndStudySessionSurviveRetry(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := NewApp(store, nil)

	now := time.Now()
	const key = "2042#C"
	problem := model.Problem{
		Key: key, ContestID: 2042, Index: "C", Name: "Test Problem",
		Status: model.StatusTodo, UpdatedAt: now.Add(-time.Hour).UTC().Format(time.RFC3339),
	}
	if _, err := store.InsertProblemsIgnore([]model.Problem{problem}); err != nil {
		t.Fatal(err)
	}
	timestamp := now.Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	batch := remote.OfflinePushBatch{
		ProblemStatuses: []remote.OfflineProblemStatus{{Key: key, Status: model.StatusSolved, UpdatedAt: timestamp, SolvedAt: timestamp}},
		Sessions:        []model.StudySession{{ClientID: "phone-session", RefKey: key, Kind: model.TimerKindProblem, Minutes: 30}},
	}
	initialVersion := app.RemoteLiveState().DataVersion
	first, err := app.PushOfflineBatch(batch)
	if err != nil || first.AppliedSessions != 1 || first.AppliedProblems != 1 || first.State.DataVersion == initialVersion {
		t.Fatalf("first push: %+v, %v", first, err)
	}
	retry, err := app.PushOfflineBatch(batch)
	if err != nil || retry.AppliedSessions != 0 || retry.AppliedProblems != 0 {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	saved, err := store.GetProblem(key)
	if err != nil || saved.Status != model.StatusSolved || saved.TimeMinutes != 30 {
		t.Fatalf("saved problem: %+v, %v", saved, err)
	}
	deleted, err := app.PushOfflineBatch(remote.OfflinePushBatch{
		DeletedSessionClientIDs: []string{batch.Sessions[0].ClientID},
	})
	if err != nil || deleted.DeletedSessions != 1 ||
		len(deleted.State.SessionTombstones) != 1 ||
		deleted.State.SessionTombstones[0].EntityKey != batch.Sessions[0].ClientID {
		t.Fatalf("deletion was not included in LAN state: %+v, %v", deleted, err)
	}
}

func TestUnavailableRemotePortDoesNotSaveBrokenConfiguration(t *testing.T) {
	// Reserve the same wildcard TCP address that the LAN remote uses.
	busy, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := NewApp(store, nil)
	defer app.remoteSrv.Stop()
	if _, err := app.SetRemoteConfig(true, busy.Addr().(*net.TCPAddr).Port); err == nil {
		t.Fatal("occupied port was accepted")
	}
	settings, err := store.GetSettings()
	if err != nil || settings.RemoteEnabled || settings.RemotePort != model.DefaultSettings().RemotePort ||
		app.GetRemoteStatus().Running {
		t.Fatalf("failed bind changed remote configuration: %+v, %v", settings, err)
	}
}

func TestRoutineFocusPreservesUnsavedTimer(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := NewApp(store, nil)

	first, err := store.CreateStudyTopic("Physics", "", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.CreateStudyTopic("AI/ML", "", "")
	if err != nil {
		t.Fatal(err)
	}
	started, err := app.StartRoutineFocus(model.TimerKindTopic, first.ID, 10)
	if err != nil || !started.Running || started.Mode != "down" || started.LimitMin != 10 {
		t.Fatalf("start focus: %+v, %v", started, err)
	}
	same, err := app.StartRoutineFocus(model.TimerKindTopic, first.ID, 5)
	if err != nil || !same.Running || *same.StartedAt != *started.StartedAt || same.LimitMin != 10 {
		t.Fatalf("repeat start changed the running timer: %+v, %v", same, err)
	}
	paused := app.timerEngine.State()
	paused.ElapsedMs, paused.StartedAt = 42000, nil
	app.timerEngine.Restore(&paused, first.Name, first.Category, first.Color, 0, app.syncedNow())
	if _, err := app.StartRoutineFocus(model.TimerKindTopic, second.ID, 10); err == nil {
		t.Fatal("switching goals discarded unsaved time")
	}
	current := app.GetTimerSnapshot()
	if current.Key != first.ID || current.TotalMs != 42000 {
		t.Fatalf("paused progress changed: %+v", current)
	}
	resumed, err := app.StartRoutineFocus(model.TimerKindTopic, first.ID, 5)
	if err != nil || resumed.LimitMin != 10 || !resumed.Running {
		t.Fatalf("resume focus changed the time limit: %+v, %v", resumed, err)
	}
}
