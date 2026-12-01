package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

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
	topic, err := createStudyTopic(s.db, name, category, color)
	if err == nil {
		_ = s.ClearTombstone("topic", topic.ID)
	}
	return topic, err
}

func createStudyTopic(exec executor, name, category, color string) (model.StudyTopic, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return model.StudyTopic{}, errors.New("study topic name is required")
	}
	cat, col := normalizeTopicMeta(category, color)
	now := time.Now().UTC().Format(time.RFC3339)
	id := fmt.Sprintf("topic:%s-%s", slugifyTopic(name), strconv.FormatInt(time.Now().UnixNano(), 36))
	_, err := exec.Exec(`
INSERT INTO study_topics (id, name, category, color, total_minutes, archived, created_at, updated_at)
VALUES (?, ?, ?, ?, 0, 0, ?, ?)`, id, name, cat, col, now, now)
	if err != nil {
		return model.StudyTopic{}, fmt.Errorf("create study topic: %w", err)
	}
	return model.StudyTopic{ID: id, Name: name, Category: cat, Color: col, CreatedAt: now, UpdatedAt: now}, nil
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
	created_at = CASE WHEN excluded.created_at != '' THEN excluded.created_at ELSE study_topics.created_at END,
	updated_at = excluded.updated_at`

func upsertTopicExec(exec executor, t model.StudyTopic, now string) error {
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

func (s *Store) ApplyOfflineStudyTopic(t model.StudyTopic) (bool, error) {
	category, color := normalizeTopicMeta(t.Category, t.Color)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.Exec(`
INSERT INTO study_topics (id, name, category, color, total_minutes, archived, created_at, updated_at)
SELECT ?, ?, ?, ?, 0, ?, COALESCE(NULLIF(?, ''), ?), COALESCE(NULLIF(?, ''), ?)
WHERE NOT EXISTS (SELECT 1 FROM sync_tombstones WHERE entity_type = 'topic' AND entity_key = ?)
ON CONFLICT(id) DO UPDATE SET name = excluded.name, category = excluded.category,
	color = excluded.color, archived = excluded.archived, updated_at = excluded.updated_at
WHERE julianday(excluded.updated_at) > julianday(study_topics.updated_at)`,
		t.ID, strings.TrimSpace(t.Name), category, color, boolToInt(t.Archived), t.CreatedAt, now, t.UpdatedAt, now, t.ID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) AddStudyTopicTime(id string, addMinutes int) (model.StudyTopic, error) {
	return addStudyTopicTime(s.db, id, addMinutes)
}

func addStudyTopicTime(query rowQuerier, id string, minutes int) (model.StudyTopic, error) {
	return scanStudyTopic(query.QueryRow(`
UPDATE study_topics SET total_minutes = total_minutes + ?, updated_at = ? WHERE id = ?
RETURNING id, name, category, color, total_minutes, archived, created_at, updated_at`,
		max(0, minutes), time.Now().UTC().Format(time.RFC3339Nano), id))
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

// RecordStudySession stores a new session and updates its linked total together.
// A supplied client ID makes the operation safe to retry after an interrupted upload.
func (s *Store) RecordStudySession(sess model.StudySession) (model.StudySession, bool, error) {
	if sess.Minutes <= 0 {
		return model.StudySession{}, false, errors.New("minutes must be positive")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.StudySession{}, false, err
	}
	defer tx.Rollback()
	if clientID := strings.TrimSpace(sess.ClientID); clientID != "" {
		const sessionByClient = `SELECT id, client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at
FROM study_sessions WHERE client_id = ?`
		existing, err := scanStudySession(tx.QueryRow(sessionByClient, clientID))
		if !errors.Is(err, sql.ErrNoRows) {
			return existing, false, err
		}
		var deleted bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM sync_tombstones WHERE entity_type = 'session' AND entity_key = ?)`, clientID).Scan(&deleted); err != nil || deleted {
			return model.StudySession{}, false, err
		}
	}
	logged, err := logStudyInTx(tx, sess, false, false)
	if err != nil {
		return model.StudySession{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return model.StudySession{}, false, err
	}
	return *logged.Session, true, nil
}

// SaveTimerStudy commits the study time, session and reset timer as one write.
func (s *Store) SaveTimerStudy(state model.TimerState, minutes int, markSolved bool, day string) (model.TimerSaveResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.TimerSaveResult{}, err
	}
	defer tx.Rollback()
	result, err := logStudyInTx(tx, model.StudySession{
		Kind: state.Kind, RefKey: state.Key, Minutes: minutes, StudyDate: day,
	}, true, markSolved)
	if err != nil {
		return model.TimerSaveResult{}, err
	}
	if err := saveTimerState(tx, &state); err != nil {
		return model.TimerSaveResult{}, err
	}
	return result, tx.Commit()
}

func logStudyInTx(tx *sql.Tx, sess model.StudySession, requireTarget, markSolved bool) (model.TimerSaveResult, error) {
	sess.RefKey = strings.TrimSpace(sess.RefKey)
	result := model.TimerSaveResult{Kind: sess.Kind, MinutesSaved: sess.Minutes, MarkedSolved: markSolved}
	if sess.RefKey != "" {
		if sess.Kind == model.TimerKindTopic {
			topic, err := addStudyTopicTime(tx, sess.RefKey, sess.Minutes)
			if err == nil {
				sess.Title, sess.Category, sess.Color = topic.Name, topic.Category, topic.Color
				result.Topic, result.TotalMinutes = &topic, topic.TotalMinutes
			} else if requireTarget || !errors.Is(err, sql.ErrNoRows) {
				return result, err
			}
		} else {
			problem, err := addProblemTime(tx, sess.RefKey, sess.Minutes, markSolved)
			if err == nil {
				sess.Title, sess.Category, sess.Color = problem.Name, "Codeforces", "#f59e0b"
				result.Problem, result.TotalMinutes = &problem, problem.TimeMinutes
			} else if requireTarget || !errors.Is(err, sql.ErrNoRows) {
				return result, err
			}
		}
	}
	result.Title = sess.Title
	if sess.Minutes == 0 && markSolved {
		return result, nil
	}
	created, err := insertStudySession(tx, sess)
	if err == nil {
		result.Session = &created
	}
	return result, err
}

func insertStudySession(query rowQuerier, sess model.StudySession) (model.StudySession, error) {
	norm, err := normalizeStudySession(sess)
	if err != nil {
		return model.StudySession{}, err
	}
	if _, err := time.Parse("2006-01-02", norm.StudyDate); err != nil {
		return model.StudySession{}, errors.New("study date must be a valid YYYY-MM-DD date")
	}
	err = query.QueryRow(`
INSERT INTO study_sessions (client_id, kind, ref_key, title, category, color, study_date, minutes, notes, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		norm.ClientID, norm.Kind, norm.RefKey, norm.Title, norm.Category, norm.Color,
		norm.StudyDate, norm.Minutes, norm.Notes, norm.CreatedAt).Scan(&norm.ID)
	return norm, err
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

func recordTombstoneInTx(exec executor, entityType, entityKey, deletedAt string) error {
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

	if err := applyMergedEntities(tx, problems, topics, sessions, tombstones); err != nil {
		return err
	}
	return tx.Commit()
}

func applyMergedEntities(tx *sql.Tx, problems []model.Problem, topics []model.StudyTopic, sessions []model.StudySession, tombstones []model.Tombstone) error {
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

	return nil
}
