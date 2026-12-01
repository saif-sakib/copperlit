package db

import (
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func clampZoom(z float64) float64 {
	if z <= 0 {
		return 1.0
	}
	if z < 0.75 {
		return 0.75
	}
	if z > 1.75 {
		return 1.75
	}
	return z
}

func clampStudyGoalMin(m int) int {
	if m <= 0 {
		return 120
	}
	if m < 15 {
		return 15
	}
	if m > 960 {
		return 960
	}
	return m
}

func clampRemotePort(p int) int {
	if p == 0 {
		return 18421
	}
	if p < 1024 {
		return 1024
	}
	if p > 65535 {
		return 65535
	}
	return p
}

func normalizeTrayClickAction(a string) string {
	if a == model.TrayClickToggleTimer {
		return model.TrayClickToggleTimer
	}
	return model.TrayClickToggleWindow
}

func normalizeGlassPillPosition(p string) string {
	switch p {
	case model.PillPosTopLeft, model.PillPosTopRight:
		return p
	default:
		return model.PillPosTopCenter
	}
}

func (s *Store) GetSettings() (model.Settings, error) {
	var cfg model.Settings
	var autoSolve, importTried, hideSolved, autoLaunch, notif, sound, celebrations, minTray, glassPillEn, remoteEn, cloudEn int
	err := s.db.QueryRow(`
SELECT handle, track_from, indices, include_contests, exclude_contests,
       goal_day, goal_week, goal_study_min, plan_mode, plan_order, auto_solve, import_tried,
       tried_min_rating, hide_solved, theme,
       auto_sync_on_launch, auto_sync_minutes, notifications_enabled, sound_enabled, celebrations_enabled,
       minimize_to_tray, tray_click_action, glass_pill_enabled, glass_pill_position, remote_enabled, remote_port,
       cloud_sync_enabled, cloud_provider, cloud_gist_id, cloud_drive_file_id, google_client_id, google_client_secret, cloud_pwa_url, ui_zoom
FROM settings WHERE id = 1`).Scan(
		&cfg.Handle, &cfg.TrackFrom, &cfg.Indices, &cfg.IncludeContests, &cfg.ExcludeContests,
		&cfg.GoalDay, &cfg.GoalWeek, &cfg.GoalStudyMin, &cfg.PlanMode, &cfg.PlanOrder, &autoSolve, &importTried,
		&cfg.TriedMinRating, &hideSolved, &cfg.Theme,
		&autoLaunch, &cfg.AutoSyncMinutes, &notif, &sound, &celebrations,
		&minTray, &cfg.TrayClickAction, &glassPillEn, &cfg.GlassPillPosition, &remoteEn, &cfg.RemotePort,
		&cloudEn, &cfg.CloudProvider, &cfg.CloudGistID, &cfg.CloudDriveFileID, &cfg.GoogleClientID, &cfg.GoogleClientSecret, &cfg.CloudPWAURL, &cfg.UIZoom,
	)
	if err != nil {
		return model.DefaultSettings(), fmt.Errorf("get settings: %w", err)
	}
	cfg.AutoSolve = autoSolve != 0
	cfg.ImportTried = importTried != 0
	cfg.HideSolved = hideSolved != 0
	cfg.AutoSyncOnLaunch = autoLaunch != 0
	cfg.NotificationsEnabled = notif != 0
	cfg.SoundEnabled = sound != 0
	cfg.CelebrationsEnabled = celebrations != 0
	cfg.MinimizeToTray = minTray != 0
	cfg.GlassPillEnabled = glassPillEn != 0
	cfg.RemoteEnabled = remoteEn != 0
	cfg.CloudSyncEnabled = cloudEn != 0
	cfg.CloudProvider = strings.TrimSpace(cfg.CloudProvider)
	cfg.CloudGistID = strings.TrimSpace(cfg.CloudGistID)
	cfg.CloudDriveFileID = strings.TrimSpace(cfg.CloudDriveFileID)
	cfg.GoogleClientID = strings.TrimSpace(cfg.GoogleClientID)
	cfg.GoogleClientSecret = strings.TrimSpace(cfg.GoogleClientSecret)
	cfg.CloudPWAURL = strings.TrimSpace(cfg.CloudPWAURL)
	if cfg.CloudPWAURL == "" {
		cfg.CloudPWAURL = model.DefaultCloudPWAURL
	}
	cfg.TrayClickAction = normalizeTrayClickAction(cfg.TrayClickAction)
	cfg.GlassPillPosition = normalizeGlassPillPosition(cfg.GlassPillPosition)
	cfg.RemotePort = clampRemotePort(cfg.RemotePort)
	cfg.UIZoom = clampZoom(cfg.UIZoom)
	cfg.GoalStudyMin = clampStudyGoalMin(cfg.GoalStudyMin)

	if cfg.GoalDay < 1 {
		cfg.GoalDay = 1
	}
	if cfg.GoalWeek < 1 {
		cfg.GoalWeek = 1
	}
	if cfg.Theme != "light" && cfg.Theme != "dark" {
		cfg.Theme = "dark"
	}
	if cfg.PlanMode != model.PlanModeNewOnly && cfg.PlanMode != model.PlanModeReplanAll {
		cfg.PlanMode = model.PlanModeNewOnly
	}
	switch cfg.PlanOrder {
	case model.PlanOrderNewest, model.PlanOrderHard, model.PlanOrderEasy, model.PlanOrderRandom:
	default:
		cfg.PlanOrder = model.PlanOrderNewest
	}
	return cfg, nil
}

func portableSettingsChanged(a, b model.Settings) bool {
	return a.Handle != b.Handle ||
		a.TrackFrom != b.TrackFrom ||
		a.Indices != b.Indices ||
		a.IncludeContests != b.IncludeContests ||
		a.ExcludeContests != b.ExcludeContests ||
		a.GoalDay != b.GoalDay ||
		a.GoalWeek != b.GoalWeek ||
		a.GoalStudyMin != b.GoalStudyMin ||
		a.PlanMode != b.PlanMode ||
		a.PlanOrder != b.PlanOrder ||
		a.AutoSolve != b.AutoSolve ||
		a.ImportTried != b.ImportTried ||
		a.TriedMinRating != b.TriedMinRating
}

func (s *Store) SaveSettings(cfg model.Settings) (model.Settings, error) {
	prev, prevErr := s.GetSettings()
	saved, err := saveSettingsRaw(s.db, cfg)
	if err != nil {
		return saved, err
	}
	existingTS, _ := s.GetMeta("settings_updated_at")
	if prevErr != nil || existingTS == "" || portableSettingsChanged(prev, saved) {
		_ = s.SetMeta("settings_updated_at", time.Now().UTC().Format(time.RFC3339Nano))
	}
	return saved, nil
}

// SaveSettingsPreserveTimestamp updates settings during cloud sync without artificially bumping settings_updated_at.
func (s *Store) SaveSettingsPreserveTimestamp(cfg model.Settings, updatedAt string) (model.Settings, error) {
	saved, err := saveSettingsRaw(s.db, cfg)
	if err != nil {
		return saved, err
	}
	if strings.TrimSpace(updatedAt) != "" {
		_ = s.SetMeta("settings_updated_at", strings.TrimSpace(updatedAt))
	}
	return saved, nil
}

func saveSettingsRaw(exec executor, cfg model.Settings) (model.Settings, error) {
	cfg.Handle = strings.TrimSpace(cfg.Handle)
	cfg.TrackFrom = strings.TrimSpace(cfg.TrackFrom)
	if cfg.TrackFrom == "" {
		cfg.TrackFrom = "2025-01-01"
	}
	if cfg.GoalDay < 1 {
		cfg.GoalDay = 1
	}
	if cfg.GoalWeek < 1 {
		cfg.GoalWeek = 1
	}
	if cfg.AutoSyncMinutes < 0 {
		cfg.AutoSyncMinutes = 0
	}
	if cfg.Theme != "light" {
		cfg.Theme = "dark"
	}
	if cfg.PlanMode != model.PlanModeReplanAll {
		cfg.PlanMode = model.PlanModeNewOnly
	}
	switch cfg.PlanOrder {
	case model.PlanOrderHard, model.PlanOrderEasy, model.PlanOrderRandom:
	default:
		cfg.PlanOrder = model.PlanOrderNewest
	}
	cfg.UIZoom = clampZoom(cfg.UIZoom)
	cfg.GoalStudyMin = clampStudyGoalMin(cfg.GoalStudyMin)
	cfg.TrayClickAction = normalizeTrayClickAction(cfg.TrayClickAction)
	cfg.GlassPillPosition = normalizeGlassPillPosition(cfg.GlassPillPosition)
	cfg.RemotePort = clampRemotePort(cfg.RemotePort)
	cfg.CloudProvider = strings.TrimSpace(cfg.CloudProvider)
	cfg.CloudGistID = strings.TrimSpace(cfg.CloudGistID)
	cfg.CloudDriveFileID = strings.TrimSpace(cfg.CloudDriveFileID)
	cfg.GoogleClientID = strings.TrimSpace(cfg.GoogleClientID)
	cfg.GoogleClientSecret = strings.TrimSpace(cfg.GoogleClientSecret)
	cfg.CloudPWAURL = strings.TrimSpace(cfg.CloudPWAURL)
	if cfg.CloudPWAURL == "" {
		cfg.CloudPWAURL = model.DefaultCloudPWAURL
	}

	_, err := exec.Exec(`
UPDATE settings SET
	handle = ?, track_from = ?, indices = ?, include_contests = ?, exclude_contests = ?,
	goal_day = ?, goal_week = ?, goal_study_min = ?, plan_mode = ?, plan_order = ?, auto_solve = ?,
	import_tried = ?, tried_min_rating = ?, hide_solved = ?, theme = ?,
	auto_sync_on_launch = ?, auto_sync_minutes = ?, notifications_enabled = ?, sound_enabled = ?, celebrations_enabled = ?,
	minimize_to_tray = ?, tray_click_action = ?, glass_pill_enabled = ?, glass_pill_position = ?, remote_enabled = ?, remote_port = ?,
	cloud_sync_enabled = ?, cloud_provider = ?, cloud_gist_id = ?, cloud_drive_file_id = ?, google_client_id = ?, google_client_secret = ?, cloud_pwa_url = ?, ui_zoom = ?
WHERE id = 1`,
		cfg.Handle, cfg.TrackFrom, cfg.Indices, cfg.IncludeContests, cfg.ExcludeContests,
		cfg.GoalDay, cfg.GoalWeek, cfg.GoalStudyMin, cfg.PlanMode, cfg.PlanOrder, boolToInt(cfg.AutoSolve),
		boolToInt(cfg.ImportTried), cfg.TriedMinRating,
		boolToInt(cfg.HideSolved), cfg.Theme, boolToInt(cfg.AutoSyncOnLaunch),
		cfg.AutoSyncMinutes, boolToInt(cfg.NotificationsEnabled), boolToInt(cfg.SoundEnabled), boolToInt(cfg.CelebrationsEnabled),
		boolToInt(cfg.MinimizeToTray), cfg.TrayClickAction, boolToInt(cfg.GlassPillEnabled), cfg.GlassPillPosition, boolToInt(cfg.RemoteEnabled), cfg.RemotePort,
		boolToInt(cfg.CloudSyncEnabled), cfg.CloudProvider, cfg.CloudGistID, cfg.CloudDriveFileID, cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.CloudPWAURL, cfg.UIZoom,
	)
	if err != nil {
		return cfg, fmt.Errorf("save settings: %w", err)
	}
	return cfg, nil
}
