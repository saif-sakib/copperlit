package main

import (
	"testing"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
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
