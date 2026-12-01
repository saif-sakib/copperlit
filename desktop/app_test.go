package main

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/remote"
	"github.com/wailsapp/wails/v2/pkg/options"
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
	cfg.CloudProvider = model.CloudProviderGoogleDrive
	cfg.CloudGistID = "gist_abc123"
	cfg.CloudDriveFileID = "drive_xyz789"
	cfg.GoogleClientID = "google_cid_123"
	cfg.GoogleClientSecret = "google_sec_456"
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
	stale.CloudProvider = ""
	stale.CloudGistID = ""
	stale.CloudDriveFileID = ""
	stale.GoogleClientID = ""
	stale.GoogleClientSecret = ""
	stale.CloudPWAURL = ""
	stale.RemoteEnabled = false
	stale.RemotePort = 18421

	saved, err := app.SaveSettings(stale)
	if err != nil {
		t.Fatalf("app.SaveSettings: %v", err)
	}
	if !saved.CloudSyncEnabled ||
		saved.CloudProvider != model.CloudProviderGoogleDrive ||
		saved.CloudGistID != "gist_abc123" ||
		saved.CloudDriveFileID != "drive_xyz789" ||
		saved.GoogleClientID != "google_cid_123" ||
		saved.GoogleClientSecret != "google_sec_456" ||
		saved.CloudPWAURL != "https://example.github.io/upsolve_tracker/" {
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

type emittedEvent struct {
	name string
	args []any
}

type fakeWindow struct {
	mu        sync.Mutex
	events    []emittedEvent
	commands  []WindowCommand
	minimized bool
}

func (f *fakeWindow) apply(cmd WindowCommand) (WindowResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands = append(f.commands, cmd)
	switch cmd.Kind {
	case windowIsMinimized:
		return WindowResult{Minimized: f.minimized}, nil
	case windowMinimize:
		f.minimized = true
	case windowShow:
		f.minimized = false
	}
	return WindowResult{}, nil
}

func (f *fakeWindow) popCommands() []WindowCommand {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]WindowCommand(nil), f.commands...)
	f.commands = nil
	return out
}

func (f *fakeWindow) emit(name string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, emittedEvent{name: name, args: args})
}

func (f *fakeWindow) popEvents() []emittedEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]emittedEvent(nil), f.events...)
	f.events = nil
	return out
}

func (f *fakeWindow) popCelebrations() []model.SolveCelebration {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []model.SolveCelebration
	for _, ev := range f.events {
		if ev.name == "problem:solved" && len(ev.args) > 0 {
			if c, ok := ev.args[0].(model.SolveCelebration); ok {
				out = append(out, c)
			}
		}
	}
	f.events = nil
	return out
}

func TestProblemSolvedEmitsCelebration(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	cfg, err := store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	cfg.GoalDay = 3
	if _, err := store.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}

	problems := []model.Problem{
		{Key: "2042#A", ContestID: 2042, Index: "A", Name: "Alpha", Rating: 1200, Status: model.StatusTodo},
		{Key: "2042#B", ContestID: 2042, Index: "B", Name: "Beta", Rating: 1500, Status: model.StatusDoing},
		{Key: "2042#C", ContestID: 2042, Index: "C", Name: "Gamma", Rating: 1700, Status: model.StatusTodo},
		{Key: "2042#D", ContestID: 2042, Index: "D", Name: "Delta", Rating: 1800, Status: model.StatusTodo},
		{Key: "2042#E", ContestID: 2042, Index: "E", Name: "Epsilon", Rating: 1900, Status: model.StatusTodo},
	}
	if _, err := store.InsertProblemsIgnore(problems); err != nil {
		t.Fatal(err)
	}
	topic, err := store.CreateStudyTopic("Graphs", "CS", "#38bdf8")
	if err != nil {
		t.Fatal(err)
	}

	app := NewApp(store, nil)
	defer func() {
		app.stopOnce.Do(func() { close(app.stopAuto) })
		app.stopCloudDebounce()
	}()
	fw := &fakeWindow{}
	app.window = fw

	// 1. UpdateProblemStatus: Todo -> In Progress does NOT emit; Todo -> Solved emits once; Solved -> Solved does NOT emit.
	if _, err := app.UpdateProblemStatus("2042#A", model.StatusDoing); err != nil {
		t.Fatal(err)
	}
	if got := fw.popCelebrations(); len(got) != 0 {
		t.Fatalf("expected no celebration for Todo->Doing, got %+v", got)
	}
	if _, err := app.UpdateProblemStatus("2042#A", model.StatusSolved); err != nil {
		t.Fatal(err)
	}
	got := fw.popCelebrations()
	if len(got) != 1 || got[0].Source != "manual" || got[0].Problems[0].Key != "2042#A" || got[0].SolvedToday != 1 || got[0].GoalJustMet {
		t.Fatalf("unexpected celebration for 2042#A: %+v", got)
	}
	if _, err := app.UpdateProblemStatus("2042#A", model.StatusSolved); err != nil {
		t.Fatal(err)
	}
	if got := fw.popCelebrations(); len(got) != 0 {
		t.Fatalf("expected no celebration for Solved->Solved, got %+v", got)
	}

	// 2. UpdateProblemDetails: Doing -> Solved emits once; updating notes on Solved does NOT emit.
	if _, err := app.UpdateProblemDetails("2042#B", "nice greedy", "", 0, model.StatusSolved); err != nil {
		t.Fatal(err)
	}
	got = fw.popCelebrations()
	if len(got) != 1 || got[0].Source != "manual" || got[0].Problems[0].Key != "2042#B" || got[0].SolvedToday != 2 {
		t.Fatalf("unexpected celebration for 2042#B: %+v", got)
	}
	if _, err := app.UpdateProblemDetails("2042#B", "edited notes", "", 0, model.StatusSolved); err != nil {
		t.Fatal(err)
	}
	if got := fw.popCelebrations(); len(got) != 0 {
		t.Fatalf("expected no celebration when editing already-Solved details, got %+v", got)
	}

	// 3. TimerSaveCurrent: saving time without solving does NOT emit; saving & marking solved emits with MinutesSaved & GoalJustMet; topic save does NOT emit.
	if _, err := app.TimerSelect("2042#D"); err != nil {
		t.Fatal(err)
	}
	stD := app.timerEngine.State()
	stD.ElapsedMs = 2 * 60000
	app.timerEngine.Restore(&stD, "Delta", "Codeforces", "#f59e0b", 1800, app.syncedNow())
	if _, err := app.TimerSaveCurrent(false); err != nil {
		t.Fatal(err)
	}
	if got := fw.popCelebrations(); len(got) != 0 {
		t.Fatalf("expected no celebration for TimerSaveCurrent(false), got %+v", got)
	}

	if _, err := app.TimerSelect("2042#C"); err != nil {
		t.Fatal(err)
	}
	stC := app.timerEngine.State()
	stC.ElapsedMs = 5 * 60000
	app.timerEngine.Restore(&stC, "Gamma", "Codeforces", "#f59e0b", 1700, app.syncedNow())
	if _, err := app.TimerSaveCurrent(true); err != nil {
		t.Fatal(err)
	}
	got = fw.popCelebrations()
	if len(got) != 1 || got[0].Source != "timer" || got[0].MinutesSaved != 5 || !got[0].GoalJustMet || got[0].SolvedToday != 3 {
		t.Fatalf("unexpected celebration for TimerSaveCurrent(true): %+v", got)
	}

	if _, err := app.TimerSelectTopic(topic.ID); err != nil {
		t.Fatal(err)
	}
	stT := app.timerEngine.State()
	stT.ElapsedMs = 3 * 60000
	app.timerEngine.Restore(&stT, topic.Name, topic.Category, topic.Color, 0, app.syncedNow())
	if _, err := app.TimerSaveCurrent(true); err != nil {
		t.Fatal(err)
	}
	if got := fw.popCelebrations(); len(got) != 0 {
		t.Fatalf("expected no celebration for topic timer save, got %+v", got)
	}

	// 4. CelebrationsEnabled=false suppresses emission.
	cfg.CelebrationsEnabled = false
	if _, err := app.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := app.UpdateProblemStatus("2042#E", model.StatusSolved); err != nil {
		t.Fatal(err)
	}
	if got := fw.popCelebrations(); len(got) != 0 {
		t.Fatalf("expected celebration suppressed when CelebrationsEnabled=false, got %+v", got)
	}
}

func TestReopenAfterMinimizingFloatOpensMainWindow(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	app := NewApp(store, nil)
	defer func() {
		app.stopOnce.Do(func() { close(app.stopAuto) })
		app.stopCloudDebounce()
	}()
	fw := &fakeWindow{}
	app.window = fw

	// 1. User explicitly enters Float mode.
	app.EnterMiniMode()
	app.miniMu.Lock()
	inMini := app.isMini
	app.miniMu.Unlock()
	if !inMini {
		t.Fatal("expected isMini=true after EnterMiniMode")
	}
	cmds := fw.popCommands()
	if len(cmds) != 1 || cmds[0].Kind != windowShow || !cmds[0].Mini {
		t.Fatalf("expected windowShow{Mini:true}, got %+v", cmds)
	}

	// 2. Float gets minimized/hidden to tray, then user reopens app via ShowFromTray / ToggleWindowVisibility.
	app.winMu.Lock()
	app.windowHidden = true
	app.winMu.Unlock()
	app.ShowFromTray()
	app.miniMu.Lock()
	inMini = app.isMini
	app.miniMu.Unlock()
	if inMini {
		t.Fatal("expected ShowFromTray to exit mini mode and open main window")
	}
	cmds = fw.popCommands()
	if len(cmds) != 1 || cmds[0].Kind != windowShow || cmds[0].Mini {
		t.Fatalf("expected windowShow{Mini:false} on reopen, got %+v", cmds)
	}

	// 3. Re-enter Float, minimize it on taskbar (not yet hidden to tray), then launch second instance -> opens main window.
	app.EnterMiniMode()
	fw.popCommands()
	fw.mu.Lock()
	fw.minimized = true
	fw.mu.Unlock()
	app.ToggleWindowVisibility()
	app.miniMu.Lock()
	inMini = app.isMini
	app.miniMu.Unlock()
	if inMini {
		t.Fatal("expected ToggleWindowVisibility while Float minimized to open main window")
	}
	cmds = fw.popCommands()
	if len(cmds) != 2 || cmds[1].Kind != windowShow || cmds[1].Mini {
		t.Fatalf("expected windowShow{Mini:false} after ToggleWindowVisibility, got %+v", cmds)
	}

	// 4. While Float is open and visible, launching app launcher again opens main window.
	app.EnterMiniMode()
	fw.popCommands()
	app.onSecondInstanceLaunch(options.SecondInstanceData{})
	app.miniMu.Lock()
	inMini = app.isMini
	app.miniMu.Unlock()
	if inMini {
		t.Fatal("expected second instance activation to open main window")
	}
	cmds = fw.popCommands()
	if len(cmds) != 1 || cmds[0].Kind != windowShow || cmds[0].Mini {
		t.Fatalf("expected windowShow{Mini:false} on second instance launch, got %+v", cmds)
	}

	// 5. ToggleFloatFromTray: main -> Float -> ExitMiniMode.
	app.ToggleFloatFromTray()
	cmds = fw.popCommands()
	if len(cmds) < 2 || cmds[len(cmds)-1].Kind != windowShow || !cmds[len(cmds)-1].Mini {
		t.Fatalf("expected ToggleFloatFromTray from main to enter Float, got %+v", cmds)
	}
	app.ToggleFloatFromTray()
	cmds = fw.popCommands()
	if len(cmds) < 2 || cmds[len(cmds)-1].Kind != windowSetMini || cmds[len(cmds)-1].Mini {
		t.Fatalf("expected ToggleFloatFromTray while in Float to exit to main, got %+v", cmds)
	}
}

func TestToggleGlassPillPersistsAndEmitsSettingsChanged(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	app := NewApp(store, nil)
	defer func() {
		app.stopOnce.Do(func() { close(app.stopAuto) })
		app.stopCloudDebounce()
	}()
	fw := &fakeWindow{}
	app.window = fw

	enabled, err := app.ToggleGlassPill()
	if err != nil || !enabled {
		t.Fatalf("first ToggleGlassPill: enabled=%v err=%v", enabled, err)
	}
	cfg, err := store.GetSettings()
	if err != nil || !cfg.GlassPillEnabled {
		t.Fatalf("expected persisted GlassPillEnabled=true, got %+v err=%v", cfg, err)
	}
	events := fw.popEvents()
	if len(events) != 1 || events[0].name != "settings:changed" {
		t.Fatalf("expected settings:changed event, got %+v", events)
	}

	cfg.GlassPillPosition = model.PillPosTopRight
	saved, err := app.SaveSettings(cfg)
	if err != nil || saved.GlassPillPosition != model.PillPosTopRight || !saved.GlassPillEnabled {
		t.Fatalf("expected SaveSettings to update GlassPillPosition, got %+v err=%v", saved, err)
	}

	enabled, err = app.ToggleGlassPill()
	if err != nil || enabled {
		t.Fatalf("second ToggleGlassPill: enabled=%v err=%v", enabled, err)
	}
}

func TestBootstrapReportsGlassPillSupport(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	app := NewApp(store, nil)
	defer func() {
		app.stopOnce.Do(func() { close(app.stopAuto) })
		app.stopCloudDebounce()
	}()

	boot, err := app.GetBootstrap()
	if err != nil {
		t.Fatalf("GetBootstrap: %v", err)
	}
	want := app.pillCtrl != nil && app.pillCtrl.Supported()
	if boot.GlassPillSupported != want {
		t.Fatalf("expected GlassPillSupported=%v, got %v", want, boot.GlassPillSupported)
	}
}
