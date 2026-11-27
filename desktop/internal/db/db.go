package db

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	_ "modernc.org/sqlite"
)

type Store struct {
	db      *sql.DB
	dataDir string
}

func ResolveDataDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("UPSOLVE_DATA_DIR")); override != "" {
		return override, nil
	}
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "upsolve-tracker"), nil
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			return filepath.Join(home, "Library", "Application Support", "upsolve-tracker"), nil
		}
	default:
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			return filepath.Join(xdg, "upsolve-tracker"), nil
		}
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			return filepath.Join(home, ".local", "share", "upsolve-tracker"), nil
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve data dir: %w", err)
	}
	return filepath.Join(cfgDir, "upsolve-tracker"), nil
}

func Open(dataDir string) (*Store, error) {
	if dataDir == "" {
		var err error
		dataDir, err = ResolveDataDir()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "tracker.db")
	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)

	pragmas := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA busy_timeout=5000;`,
		`PRAGMA foreign_keys=ON;`,
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("sqlite pragma %q: %w", p, err)
		}
	}

	s := &Store{db: sqlDB, dataDir: dataDir}
	if err := s.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS problems (
	key TEXT PRIMARY KEY,
	contest_id INTEGER NOT NULL,
	idx TEXT NOT NULL,
	name TEXT NOT NULL,
	rating INTEGER NOT NULL DEFAULT 0,
	contest_name TEXT NOT NULL DEFAULT '',
	contest_date TEXT NOT NULL DEFAULT '',
	deadline TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'Todo',
	solved_at TEXT NOT NULL DEFAULT '',
	time_minutes INTEGER NOT NULL DEFAULT 0,
	source TEXT NOT NULL DEFAULT 'Codeforces',
	tags_json TEXT NOT NULL DEFAULT '[]',
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_problems_status ON problems(status);
CREATE INDEX IF NOT EXISTS idx_problems_deadline ON problems(deadline);

CREATE TABLE IF NOT EXISTS settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	handle TEXT NOT NULL DEFAULT '',
	track_from TEXT NOT NULL DEFAULT '2025-01-01',
	indices TEXT NOT NULL DEFAULT 'C, C1, C2, D, D1, D2',
	include_contests TEXT NOT NULL DEFAULT 'Div. 2, Div. 1 + Div. 2, Educational',
	exclude_contests TEXT NOT NULL DEFAULT 'Div. 3, Div. 4',
	goal_day INTEGER NOT NULL DEFAULT 2,
	goal_week INTEGER NOT NULL DEFAULT 10,
	goal_study_min INTEGER NOT NULL DEFAULT 120,
	plan_mode TEXT NOT NULL DEFAULT 'new_only',
	plan_order TEXT NOT NULL DEFAULT 'newest',
	auto_solve INTEGER NOT NULL DEFAULT 1,
	import_tried INTEGER NOT NULL DEFAULT 0,
	tried_min_rating INTEGER NOT NULL DEFAULT 1400,
	import_vjudge INTEGER NOT NULL DEFAULT 0,
	hide_solved INTEGER NOT NULL DEFAULT 0,
	theme TEXT NOT NULL DEFAULT 'dark',
	auto_sync_on_launch INTEGER NOT NULL DEFAULT 1,
	auto_sync_minutes INTEGER NOT NULL DEFAULT 60,
	notifications_enabled INTEGER NOT NULL DEFAULT 1,
	sound_enabled INTEGER NOT NULL DEFAULT 1,
	minimize_to_tray INTEGER NOT NULL DEFAULT 1,
	tray_click_action TEXT NOT NULL DEFAULT 'toggle_window',
	remote_enabled INTEGER NOT NULL DEFAULT 0,
	remote_port INTEGER NOT NULL DEFAULT 18421,
	cloud_sync_enabled INTEGER NOT NULL DEFAULT 0,
	cloud_gist_id TEXT NOT NULL DEFAULT '',
	cloud_pwa_url TEXT NOT NULL DEFAULT 'https://saif-sakib.github.io/upsolve_tracker/',
	ui_zoom REAL NOT NULL DEFAULT 1.0
);

CREATE TABLE IF NOT EXISTS meta (
	k TEXT PRIMARY KEY,
	v TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS study_topics (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT 'General',
	color TEXT NOT NULL DEFAULT '#38bdf8',
	total_minutes INTEGER NOT NULL DEFAULT 0,
	archived INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS study_sessions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	client_id TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL,
	ref_key TEXT NOT NULL,
	title TEXT NOT NULL,
	category TEXT NOT NULL,
	color TEXT NOT NULL DEFAULT '#38bdf8',
	study_date TEXT NOT NULL,
	minutes INTEGER NOT NULL,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_study_sessions_date ON study_sessions(study_date);
CREATE INDEX IF NOT EXISTS idx_study_sessions_ref ON study_sessions(kind, ref_key);

CREATE TABLE IF NOT EXISTS sync_tombstones (
	entity_type TEXT NOT NULL,
	entity_key TEXT NOT NULL,
	deleted_at TEXT NOT NULL,
	PRIMARY KEY (entity_type, entity_key)
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}

	// Idempotent column migrations for existing databases.
	if !s.hasColumn("settings", "minimize_to_tray") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN minimize_to_tray INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("migrate minimize_to_tray: %w", err)
		}
	}
	if !s.hasColumn("settings", "ui_zoom") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN ui_zoom REAL NOT NULL DEFAULT 1.0`); err != nil {
			return fmt.Errorf("migrate ui_zoom: %w", err)
		}
	}
	if !s.hasColumn("settings", "goal_study_min") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN goal_study_min INTEGER NOT NULL DEFAULT 120`); err != nil {
			return fmt.Errorf("migrate goal_study_min: %w", err)
		}
	}
	if !s.hasColumn("settings", "tray_click_action") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN tray_click_action TEXT NOT NULL DEFAULT 'toggle_window'`); err != nil {
			return fmt.Errorf("migrate tray_click_action: %w", err)
		}
	}
	if !s.hasColumn("settings", "remote_enabled") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN remote_enabled INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate remote_enabled: %w", err)
		}
	}
	if !s.hasColumn("settings", "remote_port") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN remote_port INTEGER NOT NULL DEFAULT 18421`); err != nil {
			return fmt.Errorf("migrate remote_port: %w", err)
		}
	}
	if !s.hasColumn("settings", "cloud_sync_enabled") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN cloud_sync_enabled INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate cloud_sync_enabled: %w", err)
		}
	}
	if !s.hasColumn("settings", "cloud_gist_id") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN cloud_gist_id TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate cloud_gist_id: %w", err)
		}
	}
	if !s.hasColumn("settings", "cloud_pwa_url") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN cloud_pwa_url TEXT NOT NULL DEFAULT 'https://saif-sakib.github.io/upsolve_tracker/'`); err != nil {
			return fmt.Errorf("migrate cloud_pwa_url: %w", err)
		}
	}
	if !s.hasColumn("study_sessions", "client_id") {
		if _, err := s.db.Exec(`ALTER TABLE study_sessions ADD COLUMN client_id TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate study_sessions.client_id: %w", err)
		}
	}
	if _, err := s.db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_study_sessions_client_id ON study_sessions(client_id) WHERE client_id != ''`); err != nil {
		return fmt.Errorf("create study_sessions client_id index: %w", err)
	}
	if err := s.backfillSessionClientIDs(); err != nil {
		return fmt.Errorf("backfill study_sessions client_id: %w", err)
	}

	def := model.DefaultSettings()
	_, err := s.db.Exec(`
INSERT OR IGNORE INTO settings (
	id, handle, track_from, indices, include_contests, exclude_contests,
	goal_day, goal_week, goal_study_min, plan_mode, plan_order, auto_solve, import_tried,
	tried_min_rating, import_vjudge, hide_solved, theme,
	auto_sync_on_launch, auto_sync_minutes, notifications_enabled, sound_enabled,
	minimize_to_tray, tray_click_action, remote_enabled, remote_port,
	cloud_sync_enabled, cloud_gist_id, cloud_pwa_url, ui_zoom
) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		def.Handle, def.TrackFrom, def.Indices, def.IncludeContests, def.ExcludeContests,
		def.GoalDay, def.GoalWeek, def.GoalStudyMin, def.PlanMode, def.PlanOrder, boolToInt(def.AutoSolve),
		boolToInt(def.ImportTried), def.TriedMinRating, boolToInt(def.ImportVjudge),
		boolToInt(def.HideSolved), def.Theme, boolToInt(def.AutoSyncOnLaunch),
		def.AutoSyncMinutes, boolToInt(def.NotificationsEnabled), boolToInt(def.SoundEnabled),
		boolToInt(def.MinimizeToTray), def.TrayClickAction, boolToInt(def.RemoteEnabled), def.RemotePort,
		boolToInt(def.CloudSyncEnabled), def.CloudGistID, def.CloudPWAURL, def.UIZoom,
	)
	if err != nil {
		return fmt.Errorf("seed settings: %w", err)
	}

	var seeded string
	_ = s.db.QueryRow(`SELECT v FROM meta WHERE k = 'seeded_default_topics'`).Scan(&seeded)
	if seeded == "" {
		now := time.Now().UTC().Format(time.RFC3339)
		starterTopics := []struct {
			id, name, cat, color string
		}{
			{"topic:backend", "Backend Study", "Engineering", "#38bdf8"},
			{"topic:sysdesign", "System Design", "Engineering", "#a855f7"},
			{"topic:general", "General Study", "General", "#22c55e"},
		}
		for _, st := range starterTopics {
			if _, err := s.db.Exec(`
INSERT OR IGNORE INTO study_topics (id, name, category, color, total_minutes, archived, created_at, updated_at)
VALUES (?, ?, ?, ?, 0, 0, ?, ?)`, st.id, st.name, st.cat, st.color, now, now); err != nil {
				return fmt.Errorf("seed starter topic %s: %w", st.id, err)
			}
		}
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO meta (k, v) VALUES ('seeded_default_topics', '1')`); err != nil {
			return fmt.Errorf("mark starter topics seeded: %w", err)
		}
	}
	return nil
}

func (s *Store) backfillSessionClientIDs() error {
	rows, err := s.db.Query(`SELECT id, client_id, kind, ref_key, study_date, minutes, created_at FROM study_sessions ORDER BY id ASC`)
	if err != nil {
		return err
	}
	defer rows.Close()

	used := make(map[string]bool)
	type rowData struct {
		id        int64
		kind      string
		refKey    string
		studyDate string
		minutes   int
		createdAt string
	}
	var missing []rowData
	for rows.Next() {
		var r rowData
		var cid string
		if err := rows.Scan(&r.id, &cid, &r.kind, &r.refKey, &r.studyDate, &r.minutes, &r.createdAt); err != nil {
			return err
		}
		if cid != "" {
			used[cid] = true
		} else {
			missing = append(missing, r)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`UPDATE study_sessions SET client_id = ? WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, r := range missing {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%d|%s", r.kind, r.refKey, r.studyDate, r.minutes, r.createdAt)))
		base := "legacy-" + hex.EncodeToString(sum[:8])
		cid := base
		for suffix := 2; used[cid]; suffix++ {
			cid = fmt.Sprintf("%s-%d", base, suffix)
		}
		used[cid] = true
		if _, err := stmt.Exec(cid, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) hasColumn(table, column string) bool {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil && name == column {
			return true
		}
	}
	return false
}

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

func (s *Store) GetSettings() (model.Settings, error) {
	var cfg model.Settings
	var autoSolve, importTried, importVj, hideSolved, autoLaunch, notif, sound, minTray, remoteEn, cloudEn int
	err := s.db.QueryRow(`
SELECT handle, track_from, indices, include_contests, exclude_contests,
       goal_day, goal_week, goal_study_min, plan_mode, plan_order, auto_solve, import_tried,
       tried_min_rating, import_vjudge, hide_solved, theme,
       auto_sync_on_launch, auto_sync_minutes, notifications_enabled, sound_enabled,
       minimize_to_tray, tray_click_action, remote_enabled, remote_port,
       cloud_sync_enabled, cloud_gist_id, cloud_pwa_url, ui_zoom
FROM settings WHERE id = 1`).Scan(
		&cfg.Handle, &cfg.TrackFrom, &cfg.Indices, &cfg.IncludeContests, &cfg.ExcludeContests,
		&cfg.GoalDay, &cfg.GoalWeek, &cfg.GoalStudyMin, &cfg.PlanMode, &cfg.PlanOrder, &autoSolve, &importTried,
		&cfg.TriedMinRating, &importVj, &hideSolved, &cfg.Theme,
		&autoLaunch, &cfg.AutoSyncMinutes, &notif, &sound,
		&minTray, &cfg.TrayClickAction, &remoteEn, &cfg.RemotePort,
		&cloudEn, &cfg.CloudGistID, &cfg.CloudPWAURL, &cfg.UIZoom,
	)
	if err != nil {
		return model.DefaultSettings(), fmt.Errorf("get settings: %w", err)
	}
	cfg.AutoSolve = autoSolve != 0
	cfg.ImportTried = importTried != 0
	cfg.ImportVjudge = importVj != 0
	cfg.HideSolved = hideSolved != 0
	cfg.AutoSyncOnLaunch = autoLaunch != 0
	cfg.NotificationsEnabled = notif != 0
	cfg.SoundEnabled = sound != 0
	cfg.MinimizeToTray = minTray != 0
	cfg.RemoteEnabled = remoteEn != 0
	cfg.CloudSyncEnabled = cloudEn != 0
	cfg.CloudGistID = strings.TrimSpace(cfg.CloudGistID)
	cfg.CloudPWAURL = strings.TrimSpace(cfg.CloudPWAURL)
	if cfg.CloudPWAURL == "" {
		cfg.CloudPWAURL = model.DefaultCloudPWAURL
	}
	cfg.TrayClickAction = normalizeTrayClickAction(cfg.TrayClickAction)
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
	saved, err := s.saveSettingsRaw(cfg)
	if err != nil {
		return saved, err
	}
	existingTS, _ := s.GetMeta("settings_updated_at")
	if prevErr != nil || existingTS == "" || portableSettingsChanged(prev, saved) {
		_ = s.SetMeta("settings_updated_at", time.Now().UTC().Format(time.RFC3339))
	}
	return saved, nil
}

// SaveSettingsPreserveTimestamp updates settings during cloud sync without artificially bumping settings_updated_at.
func (s *Store) SaveSettingsPreserveTimestamp(cfg model.Settings, updatedAt string) (model.Settings, error) {
	saved, err := s.saveSettingsRaw(cfg)
	if err != nil {
		return saved, err
	}
	if strings.TrimSpace(updatedAt) != "" {
		_ = s.SetMeta("settings_updated_at", strings.TrimSpace(updatedAt))
	}
	return saved, nil
}

func (s *Store) saveSettingsRaw(cfg model.Settings) (model.Settings, error) {
	cfg.Handle = strings.TrimSpace(cfg.Handle)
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
	cfg.RemotePort = clampRemotePort(cfg.RemotePort)
	cfg.CloudGistID = strings.TrimSpace(cfg.CloudGistID)
	cfg.CloudPWAURL = strings.TrimSpace(cfg.CloudPWAURL)
	if cfg.CloudPWAURL == "" {
		cfg.CloudPWAURL = model.DefaultCloudPWAURL
	}

	_, err := s.db.Exec(`
UPDATE settings SET
	handle = ?, track_from = ?, indices = ?, include_contests = ?, exclude_contests = ?,
	goal_day = ?, goal_week = ?, goal_study_min = ?, plan_mode = ?, plan_order = ?, auto_solve = ?,
	import_tried = ?, tried_min_rating = ?, import_vjudge = ?, hide_solved = ?, theme = ?,
	auto_sync_on_launch = ?, auto_sync_minutes = ?, notifications_enabled = ?, sound_enabled = ?,
	minimize_to_tray = ?, tray_click_action = ?, remote_enabled = ?, remote_port = ?,
	cloud_sync_enabled = ?, cloud_gist_id = ?, cloud_pwa_url = ?, ui_zoom = ?
WHERE id = 1`,
		cfg.Handle, cfg.TrackFrom, cfg.Indices, cfg.IncludeContests, cfg.ExcludeContests,
		cfg.GoalDay, cfg.GoalWeek, cfg.GoalStudyMin, cfg.PlanMode, cfg.PlanOrder, boolToInt(cfg.AutoSolve),
		boolToInt(cfg.ImportTried), cfg.TriedMinRating, boolToInt(cfg.ImportVjudge),
		boolToInt(cfg.HideSolved), cfg.Theme, boolToInt(cfg.AutoSyncOnLaunch),
		cfg.AutoSyncMinutes, boolToInt(cfg.NotificationsEnabled), boolToInt(cfg.SoundEnabled),
		boolToInt(cfg.MinimizeToTray), cfg.TrayClickAction, boolToInt(cfg.RemoteEnabled), cfg.RemotePort,
		boolToInt(cfg.CloudSyncEnabled), cfg.CloudGistID, cfg.CloudPWAURL, cfg.UIZoom,
	)
	if err != nil {
		return cfg, fmt.Errorf("save settings: %w", err)
	}
	return s.GetSettings()
}

func (s *Store) ListProblems() ([]model.Problem, error) {
	rows, err := s.db.Query(`
SELECT key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
       status, solved_at, time_minutes, source, tags_json, notes, created_at, updated_at
FROM problems`)
	if err != nil {
		return nil, fmt.Errorf("list problems: %w", err)
	}
	defer rows.Close()

	out := make([]model.Problem, 0)
	for rows.Next() {
		p, err := scanProblem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate problems: %w", err)
	}
	return out, nil
}

func (s *Store) GetProblem(key string) (model.Problem, error) {
	row := s.db.QueryRow(`
SELECT key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
       status, solved_at, time_minutes, source, tags_json, notes, created_at, updated_at
FROM problems WHERE key = ?`, key)
	p, err := scanProblem(row)
	if err != nil {
		return model.Problem{}, err
	}
	return p, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProblem(r rowScanner) (model.Problem, error) {
	var p model.Problem
	var tagsJSON string
	err := r.Scan(
		&p.Key, &p.ContestID, &p.Index, &p.Name, &p.Rating, &p.ContestName, &p.ContestDate,
		&p.Deadline, &p.Status, &p.SolvedAt, &p.TimeMinutes, &p.Source, &tagsJSON, &p.Notes,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return model.Problem{}, err
	}
	p.Tags = make([]string, 0)
	if tagsJSON != "" {
		_ = json.Unmarshal([]byte(tagsJSON), &p.Tags)
		if p.Tags == nil {
			p.Tags = make([]string, 0)
		}
	}
	p.ProblemURL = model.CFProblemURL(p.ContestID, p.Index)
	p.ContestURL = model.CFContestURL(p.ContestID)
	return p, nil
}

func (s *Store) InsertProblemsIgnore(items []model.Problem) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
INSERT OR IGNORE INTO problems (
	key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
	status, solved_at, time_minutes, source, tags_json, notes, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	inserted := 0
	for _, p := range items {
		tagsBytes, _ := json.Marshal(nonNilSlice(p.Tags))
		status := p.Status
		if !model.IsValidStatus(status) {
			status = model.StatusTodo
		}
		created := p.CreatedAt
		if created == "" {
			created = now
		}
		updated := p.UpdatedAt
		if updated == "" {
			updated = now
		}
		res, err := stmt.Exec(
			p.Key, p.ContestID, strings.ToUpper(p.Index), p.Name, p.Rating, p.ContestName,
			p.ContestDate, p.Deadline, status, p.SolvedAt, p.TimeMinutes, p.Source,
			string(tagsBytes), p.Notes, created, updated,
		)
		if err != nil {
			return 0, err
		}
		if n, err := res.RowsAffected(); err == nil && n > 0 {
			inserted++
			_, _ = tx.Exec(`DELETE FROM sync_tombstones WHERE entity_type = 'problem' AND entity_key = ?`, p.Key)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

const upsertProblemSQL = `
INSERT INTO problems (
	key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
	status, solved_at, time_minutes, source, tags_json, notes, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(key) DO UPDATE SET
	name = excluded.name,
	rating = excluded.rating,
	contest_name = excluded.contest_name,
	contest_date = excluded.contest_date,
	deadline = excluded.deadline,
	status = excluded.status,
	solved_at = excluded.solved_at,
	time_minutes = excluded.time_minutes,
	source = excluded.source,
	tags_json = excluded.tags_json,
	notes = excluded.notes,
	updated_at = excluded.updated_at`

func upsertProblemExec(exec interface {
	Exec(query string, args ...any) (sql.Result, error)
}, p model.Problem, now string) error {
	tagsBytes, _ := json.Marshal(nonNilSlice(p.Tags))
	status := p.Status
	if !model.IsValidStatus(status) {
		status = model.StatusTodo
	}
	created := p.CreatedAt
	if created == "" {
		created = now
	}
	updated := p.UpdatedAt
	if updated == "" {
		updated = now
	}
	_, err := exec.Exec(upsertProblemSQL,
		p.Key, p.ContestID, strings.ToUpper(p.Index), p.Name, p.Rating, p.ContestName,
		p.ContestDate, p.Deadline, status, p.SolvedAt, p.TimeMinutes, p.Source,
		string(tagsBytes), p.Notes, created, updated,
	)
	return err
}

func (s *Store) UpsertProblem(p model.Problem) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if err := upsertProblemExec(s.db, p, now); err != nil {
		return err
	}
	return s.ClearTombstone("problem", p.Key)
}

func (s *Store) SetProblemStatus(key, status string) (model.Problem, error) {
	if !model.IsValidStatus(status) {
		return model.Problem{}, fmt.Errorf("invalid status %q", status)
	}
	cur, err := s.GetProblem(key)
	if err != nil {
		return model.Problem{}, err
	}
	solvedAt := cur.SolvedAt
	if status == model.StatusSolved {
		if solvedAt == "" {
			solvedAt = time.Now().Format(time.RFC3339)
		}
	} else if cur.Status == model.StatusSolved {
		solvedAt = ""
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.Exec(`UPDATE problems SET status = ?, solved_at = ?, updated_at = ? WHERE key = ?`,
		status, solvedAt, now, key)
	if err != nil {
		return model.Problem{}, err
	}
	return s.GetProblem(key)
}

func (s *Store) UpdateProblemDetails(key, notes, deadline string, timeMinutes int, status string) (model.Problem, error) {
	cur, err := s.GetProblem(key)
	if err != nil {
		return model.Problem{}, err
	}
	if status == "" {
		status = cur.Status
	}
	if !model.IsValidStatus(status) {
		return model.Problem{}, fmt.Errorf("invalid status %q", status)
	}
	if timeMinutes < 0 {
		timeMinutes = 0
	}
	solvedAt := cur.SolvedAt
	if status == model.StatusSolved {
		if solvedAt == "" {
			solvedAt = time.Now().Format(time.RFC3339)
		}
	} else if cur.Status == model.StatusSolved {
		solvedAt = ""
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.Exec(`
UPDATE problems SET notes = ?, deadline = ?, time_minutes = ?, status = ?, solved_at = ?, updated_at = ?
WHERE key = ?`,
		notes, strings.TrimSpace(deadline), timeMinutes, status, solvedAt, now, key)
	if err != nil {
		return model.Problem{}, err
	}
	return s.GetProblem(key)
}

func (s *Store) AddProblemTime(key string, addMinutes int, markSolved bool) (model.Problem, error) {
	cur, err := s.GetProblem(key)
	if err != nil {
		return model.Problem{}, err
	}
	if addMinutes < 0 {
		addMinutes = 0
	}
	total := cur.TimeMinutes + addMinutes
	status := cur.Status
	solvedAt := cur.SolvedAt
	if markSolved {
		status = model.StatusSolved
		if solvedAt == "" {
			solvedAt = time.Now().Format(time.RFC3339)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.Exec(`
UPDATE problems SET time_minutes = ?, status = ?, solved_at = ?, updated_at = ?
WHERE key = ?`, total, status, solvedAt, now, key)
	if err != nil {
		return model.Problem{}, err
	}
	return s.GetProblem(key)
}

func (s *Store) DeleteProblem(key string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`DELETE FROM problems WHERE key = ?`, key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := recordTombstoneInTx(tx, "problem", key, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) BulkUpdateDeadlines(deadlines map[string]string) error {
	if len(deadlines) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`UPDATE problems SET deadline = ?, updated_at = ? WHERE key = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	for key, dl := range deadlines {
		if _, err := stmt.Exec(dl, now, key); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type MetadataPatch struct {
	Key         string
	Rating      int
	ContestName string
	ContestDate string
	Tags        []string
	Name        string
}

func (s *Store) BulkUpdateMetadata(patches []MetadataPatch) (int, error) {
	if len(patches) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
UPDATE problems SET name = ?, rating = ?, contest_name = ?, contest_date = ?, tags_json = ?, updated_at = ?
WHERE key = ?`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, p := range patches {
		tagsBytes, _ := json.Marshal(nonNilSlice(p.Tags))
		if _, err := stmt.Exec(p.Name, p.Rating, p.ContestName, p.ContestDate, string(tagsBytes), now, p.Key); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(patches), nil
}

func (s *Store) BulkMarkSolved(solvedTimes map[string]string) (int, error) {
	if len(solvedTimes) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`UPDATE problems SET status = ?, solved_at = ?, updated_at = ? WHERE key = ?`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	for key, ts := range solvedTimes {
		if _, err := stmt.Exec(model.StatusSolved, ts, now, key); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(solvedTimes), nil
}

func (s *Store) BulkRevertToTodo(keys []string) (int, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`UPDATE problems SET status = ?, solved_at = '', updated_at = ? WHERE key = ?`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	for _, key := range keys {
		if _, err := stmt.Exec(model.StatusTodo, now, key); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(keys), nil
}

func (s *Store) GetMeta(key string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT v FROM meta WHERE k = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

func (s *Store) SetMeta(key, val string) error {
	_, err := s.db.Exec(`INSERT INTO meta (k, v) VALUES (?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, key, val)
	return err
}

func (s *Store) DeleteMeta(key string) error {
	_, err := s.db.Exec(`DELETE FROM meta WHERE k = ?`, key)
	return err
}

func (s *Store) GetTimerState() (*model.TimerState, error) {
	raw, err := s.GetMeta("timer_state")
	if err != nil || raw == "" {
		return nil, err
	}
	var st model.TimerState
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return nil, nil
	}
	if st.Key == "" {
		return nil, nil
	}
	return &st, nil
}

func (s *Store) SaveTimerState(st *model.TimerState) error {
	if st == nil || st.Key == "" {
		return s.DeleteMeta("timer_state")
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.SetMeta("timer_state", string(b))
}

func (s *Store) ClearTimerState() error {
	return s.DeleteMeta("timer_state")
}

// --- Study Topics & Study Sessions ---

func slugifyTopic(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 24 {
			break
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "custom"
	}
	return res
}

func normalizeTopicMeta(category, color string) (string, string) {
	cat := strings.TrimSpace(category)
	if cat == "" {
		cat = "General"
	}
	col := strings.TrimSpace(color)
	if col == "" || !strings.HasPrefix(col, "#") {
		col = "#38bdf8"
	}
	return cat, col
}

func scanStudyTopic(r rowScanner) (model.StudyTopic, error) {
	var t model.StudyTopic
	var archived int
	err := r.Scan(
		&t.ID, &t.Name, &t.Category, &t.Color, &t.TotalMinutes, &archived, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return model.StudyTopic{}, err
	}
	t.Archived = archived != 0
	return t, nil
}

func (s *Store) ListStudyTopics() ([]model.StudyTopic, error) {
	return s.listStudyTopics(false)
}

func (s *Store) ListAllStudyTopics() ([]model.StudyTopic, error) {
	return s.listStudyTopics(true)
}

func (s *Store) listStudyTopics(includeArchived bool) ([]model.StudyTopic, error) {
	query := `
SELECT id, name, category, color, total_minutes, archived, created_at, updated_at
FROM study_topics`
	if !includeArchived {
		query += ` WHERE archived = 0`
	}
	query += ` ORDER BY updated_at DESC, name ASC`
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("list study topics: %w", err)
	}
	defer rows.Close()

	out := make([]model.StudyTopic, 0)
	for rows.Next() {
		t, err := scanStudyTopic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetStudyTopic(id string) (model.StudyTopic, error) {
	row := s.db.QueryRow(`
SELECT id, name, category, color, total_minutes, archived, created_at, updated_at
FROM study_topics WHERE id = ?`, id)
	return scanStudyTopic(row)
}

func (s *Store) CreateStudyTopic(name, category, color string) (model.StudyTopic, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return model.StudyTopic{}, errors.New("study topic name is required")
	}
	cat, col := normalizeTopicMeta(category, color)
	now := time.Now().UTC().Format(time.RFC3339)
	id := fmt.Sprintf("topic:%s-%s", slugifyTopic(name), strconv.FormatInt(time.Now().UnixNano(), 36))
	_, err := s.db.Exec(`
INSERT INTO study_topics (id, name, category, color, total_minutes, archived, created_at, updated_at)
VALUES (?, ?, ?, ?, 0, 0, ?, ?)`, id, name, cat, col, now, now)
	if err != nil {
		return model.StudyTopic{}, fmt.Errorf("create study topic: %w", err)
	}
	_ = s.ClearTombstone("topic", id)
	return s.GetStudyTopic(id)
}

func (s *Store) UpdateStudyTopic(id, name, category, color string) (model.StudyTopic, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return model.StudyTopic{}, errors.New("study topic name is required")
	}
	cat, col := normalizeTopicMeta(category, color)
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`
UPDATE study_topics SET name = ?, category = ?, color = ?, updated_at = ? WHERE id = ?`,
		name, cat, col, now, id)
	if err != nil {
		return model.StudyTopic{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.StudyTopic{}, sql.ErrNoRows
	}
	return s.GetStudyTopic(id)
}

const upsertTopicSQL = `
INSERT INTO study_topics (id, name, category, color, total_minutes, archived, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	name = excluded.name,
	category = excluded.category,
	color = excluded.color,
	total_minutes = excluded.total_minutes,
	archived = excluded.archived,
	updated_at = excluded.updated_at`

func upsertTopicExec(exec interface {
	Exec(query string, args ...any) (sql.Result, error)
}, t model.StudyTopic, now string) error {
	name := strings.TrimSpace(t.Name)
	if t.ID == "" || name == "" {
		return errors.New("topic id and name are required")
	}
	cat, col := normalizeTopicMeta(t.Category, t.Color)
	created := t.CreatedAt
	if created == "" {
		created = now
	}
	updated := t.UpdatedAt
	if updated == "" {
		updated = now
	}
	mins := t.TotalMinutes
	if mins < 0 {
		mins = 0
	}
	_, err := exec.Exec(upsertTopicSQL,
		t.ID, name, cat, col, mins, boolToInt(t.Archived), created, updated)
	return err
}

func (s *Store) UpsertStudyTopic(t model.StudyTopic) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if err := upsertTopicExec(s.db, t, now); err != nil {
		return err
	}
	return s.ClearTombstone("topic", t.ID)
}

func (s *Store) AddStudyTopicTime(id string, addMinutes int) (model.StudyTopic, error) {
	if addMinutes < 0 {
		addMinutes = 0
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.Exec(`
UPDATE study_topics SET total_minutes = total_minutes + ?, updated_at = ? WHERE id = ?`,
		addMinutes, now, id)
	if err != nil {
		return model.StudyTopic{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.StudyTopic{}, sql.ErrNoRows
	}
	return s.GetStudyTopic(id)
}

func (s *Store) DeleteStudyTopic(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`DELETE FROM study_topics WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if err := recordTombstoneInTx(tx, "topic", id, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

func generateClientID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "sess-" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("sess-%x", time.Now().UnixNano())
}

func scanStudySession(r rowScanner) (model.StudySession, error) {
	var sess model.StudySession
	err := r.Scan(
		&sess.ID, &sess.ClientID, &sess.Kind, &sess.RefKey, &sess.Title, &sess.Category,
		&sess.Color, &sess.StudyDate, &sess.Minutes, &sess.Notes, &sess.CreatedAt,
	)
	return sess, err
}

func normalizeStudySession(sess model.StudySession) (model.StudySession, error) {
	if sess.Minutes <= 0 {
		return model.StudySession{}, errors.New("study session minutes must be greater than 0")
	}
	kind := sess.Kind
	if kind != model.TimerKindTopic {
		kind = model.TimerKindProblem
	}
	title := strings.TrimSpace(sess.Title)
	if title == "" {
		title = strings.TrimSpace(sess.RefKey)
	}
	if title == "" {
		title = "Study Session"
	}
	cat, col := normalizeTopicMeta(sess.Category, sess.Color)
	if kind == model.TimerKindProblem && strings.TrimSpace(sess.Category) == "" {
		cat = "Codeforces"
		if strings.TrimSpace(sess.Color) == "" {
			col = "#f59e0b"
		}
	}
	studyDate := strings.TrimSpace(sess.StudyDate)
	if studyDate == "" {
		studyDate = time.Now().In(time.Local).Format("2006-01-02")
	}
	createdAt := strings.TrimSpace(sess.CreatedAt)
	if createdAt == "" {
		createdAt = time.Now().Format(time.RFC3339)
	}
	clientID := strings.TrimSpace(sess.ClientID)
	if clientID == "" {
		clientID = generateClientID()
	}
	return model.StudySession{
		ClientID:  clientID,
		Kind:      kind,
		RefKey:    strings.TrimSpace(sess.RefKey),
		Title:     title,
		Category:  cat,
		Color:     col,
		StudyDate: studyDate,
		Minutes:   sess.Minutes,
		Notes:     strings.TrimSpace(sess.Notes),
		CreatedAt: createdAt,
	}, nil
}

func (s *Store) AddStudySession(sess model.StudySession) (model.StudySession, error) {
	norm, err := normalizeStudySession(sess)
	if err != nil {
		return model.StudySession{}, err
	}
	res, err := s.db.Exec(`
INSERT INTO study_sessions (client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		norm.ClientID, norm.Kind, norm.RefKey, norm.Title, norm.Category, norm.Color,
		norm.StudyDate, norm.Minutes, norm.Notes, norm.CreatedAt)
	if err != nil {
		return model.StudySession{}, fmt.Errorf("add study session: %w", err)
	}
	_ = s.ClearTombstone("session", norm.ClientID)
	id, err := res.LastInsertId()
	if err != nil {
		return model.StudySession{}, err
	}
	row := s.db.QueryRow(`
SELECT id, client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at
FROM study_sessions WHERE id = ?`, id)
	return scanStudySession(row)
}

// InsertStudySessionIfAbsent inserts a study session once per client_id (idempotent offline sync).
func (s *Store) InsertStudySessionIfAbsent(sess model.StudySession) (model.StudySession, bool, error) {
	norm, err := normalizeStudySession(sess)
	if err != nil {
		return model.StudySession{}, false, err
	}
	row := s.db.QueryRow(`
SELECT id, client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at
FROM study_sessions WHERE client_id = ?`, norm.ClientID)
	if existing, scanErr := scanStudySession(row); scanErr == nil {
		return existing, false, nil
	} else if !errors.Is(scanErr, sql.ErrNoRows) {
		return model.StudySession{}, false, scanErr
	}

	res, err := s.db.Exec(`
INSERT OR IGNORE INTO study_sessions (client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		norm.ClientID, norm.Kind, norm.RefKey, norm.Title, norm.Category, norm.Color,
		norm.StudyDate, norm.Minutes, norm.Notes, norm.CreatedAt)
	if err != nil {
		return model.StudySession{}, false, fmt.Errorf("insert study session if absent: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		row := s.db.QueryRow(`
SELECT id, client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at
FROM study_sessions WHERE client_id = ?`, norm.ClientID)
		existing, scanErr := scanStudySession(row)
		return existing, false, scanErr
	}
	_ = s.ClearTombstone("session", norm.ClientID)
	id, err := res.LastInsertId()
	if err != nil {
		return model.StudySession{}, true, err
	}
	row = s.db.QueryRow(`
SELECT id, client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at
FROM study_sessions WHERE id = ?`, id)
	created, err := scanStudySession(row)
	return created, true, err
}

func (s *Store) ListStudySessions() ([]model.StudySession, error) {
	return s.ListRecentStudySessions(0)
}

func (s *Store) ListRecentStudySessions(limit int) ([]model.StudySession, error) {
	query := `
SELECT id, client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at
FROM study_sessions
ORDER BY study_date DESC, id DESC`
	var rows *sql.Rows
	var err error
	if limit > 0 {
		rows, err = s.db.Query(query+` LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(query)
	}
	if err != nil {
		return nil, fmt.Errorf("list study sessions: %w", err)
	}
	defer rows.Close()

	out := make([]model.StudySession, 0)
	for rows.Next() {
		sess, err := scanStudySession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

func deleteSessionInTx(tx *sql.Tx, id int64, clientID, kind, refKey string, mins int) error {
	if _, err := tx.Exec(`DELETE FROM study_sessions WHERE id = ?`, id); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if refKey != "" && mins > 0 {
		if kind == model.TimerKindTopic {
			if _, err := tx.Exec(`UPDATE study_topics SET total_minutes = MAX(0, total_minutes - ?), updated_at = ? WHERE id = ?`, mins, now, refKey); err != nil {
				return err
			}
		} else if kind == model.TimerKindProblem {
			if _, err := tx.Exec(`UPDATE problems SET time_minutes = MAX(0, time_minutes - ?), updated_at = ? WHERE key = ?`, mins, now, refKey); err != nil {
				return err
			}
		}
	}
	if clientID != "" {
		if err := recordTombstoneInTx(tx, "session", clientID, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteStudySession(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var clientID, kind, refKey string
	var mins int
	err = tx.QueryRow(`SELECT client_id, kind, ref_key, minutes FROM study_sessions WHERE id = ?`, id).
		Scan(&clientID, &kind, &refKey, &mins)
	if err != nil {
		return err
	}
	if err := deleteSessionInTx(tx, id, clientID, kind, refKey, mins); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteStudySessionByClientID(clientID string) (bool, error) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return false, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	var kind, refKey string
	var mins int
	err = tx.QueryRow(`SELECT id, kind, ref_key, minutes FROM study_sessions WHERE client_id = ?`, clientID).
		Scan(&id, &kind, &refKey, &mins)
	if errors.Is(err, sql.ErrNoRows) {
		if err := recordTombstoneInTx(tx, "session", clientID, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	if err := deleteSessionInTx(tx, id, clientID, kind, refKey, mins); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// --- Sync Tombstones & Atomic Sync Merge ---

func recordTombstoneInTx(exec interface {
	Exec(query string, args ...any) (sql.Result, error)
}, entityType, entityKey, deletedAt string) error {
	if entityType == "" || entityKey == "" {
		return nil
	}
	if deletedAt == "" {
		deletedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := exec.Exec(`
INSERT INTO sync_tombstones (entity_type, entity_key, deleted_at)
VALUES (?, ?, ?)
ON CONFLICT(entity_type, entity_key) DO UPDATE SET
	deleted_at = CASE WHEN excluded.deleted_at > sync_tombstones.deleted_at THEN excluded.deleted_at ELSE sync_tombstones.deleted_at END`,
		entityType, entityKey, deletedAt)
	return err
}

func (s *Store) RecordTombstone(entityType, entityKey, deletedAt string) error {
	return recordTombstoneInTx(s.db, entityType, entityKey, deletedAt)
}

func (s *Store) ClearTombstone(entityType, entityKey string) error {
	if entityType == "" || entityKey == "" {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM sync_tombstones WHERE entity_type = ? AND entity_key = ?`, entityType, entityKey)
	return err
}

func (s *Store) ListTombstones() ([]model.Tombstone, error) {
	rows, err := s.db.Query(`SELECT entity_type, entity_key, deleted_at FROM sync_tombstones ORDER BY entity_type, entity_key`)
	if err != nil {
		return nil, fmt.Errorf("list tombstones: %w", err)
	}
	defer rows.Close()

	out := make([]model.Tombstone, 0)
	for rows.Next() {
		var tb model.Tombstone
		if err := rows.Scan(&tb.EntityType, &tb.EntityKey, &tb.DeletedAt); err != nil {
			return nil, err
		}
		out = append(out, tb)
	}
	return out, rows.Err()
}

func (s *Store) ApplyMergedSyncState(
	problems []model.Problem,
	topics []model.StudyTopic,
	sessions []model.StudySession,
	tombstones []model.Tombstone,
) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM sync_tombstones`); err != nil {
		return fmt.Errorf("clear tombstones: %w", err)
	}

	keptProblems := make(map[string]bool, len(problems))
	for _, p := range problems {
		keptProblems[p.Key] = true
	}
	keptTopics := make(map[string]bool, len(topics))
	for _, t := range topics {
		keptTopics[t.ID] = true
	}

	for _, tb := range tombstones {
		if err := recordTombstoneInTx(tx, tb.EntityType, tb.EntityKey, tb.DeletedAt); err != nil {
			return err
		}
		switch tb.EntityType {
		case "problem":
			if !keptProblems[tb.EntityKey] {
				if _, err := tx.Exec(`DELETE FROM problems WHERE key = ?`, tb.EntityKey); err != nil {
					return err
				}
			}
		case "topic":
			if !keptTopics[tb.EntityKey] {
				if _, err := tx.Exec(`DELETE FROM study_topics WHERE id = ?`, tb.EntityKey); err != nil {
					return err
				}
			}
		case "session":
			if _, err := tx.Exec(`DELETE FROM study_sessions WHERE client_id = ?`, tb.EntityKey); err != nil {
				return err
			}
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	for _, p := range problems {
		if p.Key == "" {
			continue
		}
		if err := upsertProblemExec(tx, p, now); err != nil {
			return fmt.Errorf("upsert synced problem %s: %w", p.Key, err)
		}
	}
	for _, t := range topics {
		if t.ID == "" || strings.TrimSpace(t.Name) == "" {
			continue
		}
		if err := upsertTopicExec(tx, t, now); err != nil {
			return fmt.Errorf("upsert synced topic %s: %w", t.ID, err)
		}
	}

	sessStmt, err := tx.Prepare(`
INSERT OR IGNORE INTO study_sessions (client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer sessStmt.Close()

	for _, sess := range sessions {
		if sess.Minutes <= 0 {
			continue
		}
		norm, err := normalizeStudySession(sess)
		if err != nil {
			continue
		}
		if _, err := sessStmt.Exec(
			norm.ClientID, norm.Kind, norm.RefKey, norm.Title, norm.Category, norm.Color,
			norm.StudyDate, norm.Minutes, norm.Notes, norm.CreatedAt,
		); err != nil {
			return fmt.Errorf("insert synced session %s: %w", norm.ClientID, err)
		}
	}

	return tx.Commit()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
