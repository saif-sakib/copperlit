package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	_ "modernc.org/sqlite"
)

type Store struct {
	db      *sql.DB
	dataDir string
}

type rowScanner interface {
	Scan(dest ...any) error
}

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

type executor interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func ResolveDataDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("COPPERLIT_DATA_DIR")); override != "" {
		return override, nil
	}
	if override := strings.TrimSpace(os.Getenv("UPSOLVE_DATA_DIR")); override != "" {
		return override, nil
	}
	switch runtime.GOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return profileDataDir(appData), nil
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			return profileDataDir(filepath.Join(home, "Library", "Application Support")), nil
		}
	default:
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
			return profileDataDir(xdg), nil
		}
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			return profileDataDir(filepath.Join(home, ".local", "share")), nil
		}
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve data dir: %w", err)
	}
	return profileDataDir(cfgDir), nil
}

func profileDataDir(base string) string {
	copperlit := filepath.Join(base, "copperlit")
	legacy := filepath.Join(base, "upsolve-tracker")
	// Open the existing database in place, including its WAL and credentials.
	if _, err := os.Stat(filepath.Join(copperlit, "tracker.db")); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(filepath.Join(legacy, "tracker.db")); !errors.Is(err, os.ErrNotExist) {
			return legacy
		}
	}
	return copperlit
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
	deadline_auto INTEGER NOT NULL DEFAULT 0,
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
CREATE INDEX IF NOT EXISTS idx_problems_solved_date ON problems(solved_at) WHERE status = 'Solved';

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
	hide_solved INTEGER NOT NULL DEFAULT 0,
	theme TEXT NOT NULL DEFAULT 'dark',
	auto_sync_on_launch INTEGER NOT NULL DEFAULT 1,
	auto_sync_minutes INTEGER NOT NULL DEFAULT 60,
	notifications_enabled INTEGER NOT NULL DEFAULT 1,
	sound_enabled INTEGER NOT NULL DEFAULT 1,
	celebrations_enabled INTEGER NOT NULL DEFAULT 1,
	minimize_to_tray INTEGER NOT NULL DEFAULT 1,
	tray_click_action TEXT NOT NULL DEFAULT 'toggle_window',
	glass_pill_enabled INTEGER NOT NULL DEFAULT 0,
	glass_pill_position TEXT NOT NULL DEFAULT 'top_center',
	remote_enabled INTEGER NOT NULL DEFAULT 0,
	remote_port INTEGER NOT NULL DEFAULT 18421,
	cloud_sync_enabled INTEGER NOT NULL DEFAULT 0,
	cloud_provider TEXT NOT NULL DEFAULT '',
	cloud_gist_id TEXT NOT NULL DEFAULT '',
	cloud_drive_file_id TEXT NOT NULL DEFAULT '',
	google_client_id TEXT NOT NULL DEFAULT '',
	google_client_secret TEXT NOT NULL DEFAULT '',
	cloud_pwa_url TEXT NOT NULL DEFAULT '',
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

CREATE TABLE IF NOT EXISTS routine_goals (
	id TEXT NOT NULL PRIMARY KEY,
	title TEXT NOT NULL,
	kind TEXT NOT NULL CHECK (kind IN ('study', 'solves', 'problem', 'task')),
	ref_key TEXT NOT NULL,
	target INTEGER NOT NULL CHECK (target > 0),
	minimum INTEGER NOT NULL CHECK (minimum >= 0 AND minimum < target),
	start_date TEXT NOT NULL,
	weekdays INTEGER NOT NULL CHECK (weekdays BETWEEN 0 AND 127)
);

CREATE TABLE IF NOT EXISTS routine_check_ins (
	goal_id TEXT NOT NULL REFERENCES routine_goals(id) ON DELETE CASCADE,
	day TEXT NOT NULL,
	action TEXT NOT NULL CHECK (action IN ('done', 'skip')),
	PRIMARY KEY (goal_id, day)
);

CREATE TABLE IF NOT EXISTS routine_minimum_days (
	day TEXT NOT NULL PRIMARY KEY
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}

	// Idempotent column migrations for existing databases.
	if !s.hasColumn("problems", "deadline_auto") {
		if _, err := s.db.Exec(`ALTER TABLE problems ADD COLUMN deadline_auto INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate deadline_auto: %w", err)
		}
	}
	if !s.hasColumn("settings", "minimize_to_tray") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN minimize_to_tray INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("migrate minimize_to_tray: %w", err)
		}
	}
	if !s.hasColumn("settings", "celebrations_enabled") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN celebrations_enabled INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("migrate celebrations_enabled: %w", err)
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
	if !s.hasColumn("settings", "glass_pill_enabled") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN glass_pill_enabled INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate glass_pill_enabled: %w", err)
		}
	}
	if !s.hasColumn("settings", "glass_pill_position") {
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN glass_pill_position TEXT NOT NULL DEFAULT 'top_center'`); err != nil {
			return fmt.Errorf("migrate glass_pill_position: %w", err)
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
		if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN cloud_pwa_url TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate cloud_pwa_url: %w", err)
		}
	}
	for _, col := range []string{"cloud_provider", "cloud_drive_file_id", "google_client_id", "google_client_secret"} {
		if !s.hasColumn("settings", col) {
			if _, err := s.db.Exec(`ALTER TABLE settings ADD COLUMN ` + col + ` TEXT NOT NULL DEFAULT ''`); err != nil {
				return fmt.Errorf("migrate %s: %w", col, err)
			}
		}
	}
	if _, err := s.db.Exec(`UPDATE settings SET cloud_provider = 'gist' WHERE cloud_sync_enabled = 1 AND cloud_gist_id != '' AND cloud_provider = ''`); err != nil {
		return fmt.Errorf("backfill cloud_provider: %w", err)
	}
	if _, err := s.db.Exec(`UPDATE settings SET cloud_pwa_url = ? WHERE rtrim(trim(cloud_pwa_url), '/') = rtrim(?, '/')`,
		model.DefaultCloudPWAURL, model.LegacyCloudPWAURL); err != nil {
		return fmt.Errorf("update default phone app URL: %w", err)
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
	if s.hasColumn("settings", "import_vjudge") {
		_, _ = s.db.Exec(`ALTER TABLE settings DROP COLUMN import_vjudge`)
	}
	_, _ = s.db.Exec(`DELETE FROM meta WHERE k = 'vjudge_user'`)

	def := model.DefaultSettings()
	_, err := s.db.Exec(`
INSERT OR IGNORE INTO settings (
	id, handle, track_from, indices, include_contests, exclude_contests,
	goal_day, goal_week, goal_study_min, plan_mode, plan_order, auto_solve, import_tried,
	tried_min_rating, hide_solved, theme,
	auto_sync_on_launch, auto_sync_minutes, notifications_enabled, sound_enabled, celebrations_enabled,
	minimize_to_tray, tray_click_action, glass_pill_enabled, glass_pill_position, remote_enabled, remote_port,
	cloud_sync_enabled, cloud_provider, cloud_gist_id, cloud_drive_file_id, google_client_id, google_client_secret, cloud_pwa_url, ui_zoom
) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		def.Handle, def.TrackFrom, def.Indices, def.IncludeContests, def.ExcludeContests,
		def.GoalDay, def.GoalWeek, def.GoalStudyMin, def.PlanMode, def.PlanOrder, boolToInt(def.AutoSolve),
		boolToInt(def.ImportTried), def.TriedMinRating,
		boolToInt(def.HideSolved), def.Theme, boolToInt(def.AutoSyncOnLaunch),
		def.AutoSyncMinutes, boolToInt(def.NotificationsEnabled), boolToInt(def.SoundEnabled), boolToInt(def.CelebrationsEnabled),
		boolToInt(def.MinimizeToTray), def.TrayClickAction, boolToInt(def.GlassPillEnabled), def.GlassPillPosition, boolToInt(def.RemoteEnabled), def.RemotePort,
		boolToInt(def.CloudSyncEnabled), def.CloudProvider, def.CloudGistID, def.CloudDriveFileID, def.GoogleClientID, def.GoogleClientSecret, def.CloudPWAURL, def.UIZoom,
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
		base := model.LegacyStudySessionID(model.StudySession{
			Kind: r.kind, RefKey: r.refKey, StudyDate: r.studyDate, Minutes: r.minutes, CreatedAt: r.createdAt,
		})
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

func (s *Store) GetMeta(key string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT v FROM meta WHERE k = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

func (s *Store) SetMeta(key, val string) error {
	return setMeta(s.db, key, val)
}

func setMeta(exec executor, key, val string) error {
	_, err := exec.Exec(`INSERT INTO meta (k, v) VALUES (?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, key, val)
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
	return saveTimerState(s.db, st)
}

func saveTimerState(exec executor, st *model.TimerState) error {
	if st == nil || st.Key == "" {
		_, err := exec.Exec(`DELETE FROM meta WHERE k = 'timer_state'`)
		return err
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = exec.Exec(`INSERT INTO meta (k, v) VALUES ('timer_state', ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, string(b))
	return err
}

func (s *Store) ClearTimerState() error {
	return s.DeleteMeta("timer_state")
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
