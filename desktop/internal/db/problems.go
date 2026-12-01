package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/planner"
)

const problemColumns = `key, contest_id, idx, name, rating, contest_name, contest_date, deadline,
       status, solved_at, time_minutes, source, tags_json, notes, created_at, updated_at, deadline_auto`

const selectPendingProblems = `SELECT ` + problemColumns + ` FROM problems WHERE status IN (?, ?)`

func (s *Store) ListProblems() ([]model.Problem, error) {
	return listProblems(s.db, `SELECT `+problemColumns+` FROM problems`)
}

func (s *Store) ListPendingProblems() ([]model.Problem, error) {
	return listProblems(s.db, selectPendingProblems, model.StatusTodo, model.StatusDoing)
}

func listProblems(db interface {
	Query(string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]model.Problem, error) {
	rows, err := db.Query(query, args...)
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
	return getProblem(s.db, key)
}

func getProblem(query rowQuerier, key string) (model.Problem, error) {
	return scanProblem(query.QueryRow(`SELECT `+problemColumns+` FROM problems WHERE key = ?`, key))
}

func scanProblem(r rowScanner) (model.Problem, error) {
	var p model.Problem
	var tagsJSON string
	err := r.Scan(
		&p.Key, &p.ContestID, &p.Index, &p.Name, &p.Rating, &p.ContestName, &p.ContestDate,
		&p.Deadline, &p.Status, &p.SolvedAt, &p.TimeMinutes, &p.Source, &tagsJSON, &p.Notes,
		&p.CreatedAt, &p.UpdatedAt, &p.DeadlineAuto,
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
	return s.insertProblems(items, false)
}

// AddManualProblem restores a previously deleted key and preserves any existing row.
func (s *Store) AddManualProblem(p model.Problem) error {
	_, err := s.insertProblems([]model.Problem{p}, true)
	return err
}

func (s *Store) insertProblems(items []model.Problem, restoreDeleted bool) (int, error) {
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
) SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
WHERE ? OR NOT EXISTS (SELECT 1 FROM sync_tombstones WHERE entity_type = 'problem' AND entity_key = ?)`)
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
			string(tagsBytes), p.Notes, created, updated, restoreDeleted, p.Key,
		)
		if err != nil {
			return 0, err
		}
		if n, err := res.RowsAffected(); err == nil && n > 0 {
			inserted++
			if restoreDeleted {
				if _, err := tx.Exec(`DELETE FROM sync_tombstones WHERE entity_type = 'problem' AND entity_key = ?`, p.Key); err != nil {
					return 0, err
				}
			}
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
	deadline_auto = CASE WHEN problems.deadline = excluded.deadline THEN problems.deadline_auto ELSE 0 END,
	deadline = excluded.deadline,
	status = excluded.status,
	solved_at = excluded.solved_at,
	time_minutes = excluded.time_minutes,
	source = excluded.source,
	tags_json = excluded.tags_json,
	notes = excluded.notes,
	created_at = CASE WHEN excluded.created_at != '' THEN excluded.created_at ELSE problems.created_at END,
	updated_at = excluded.updated_at`

func upsertProblemExec(exec executor, p model.Problem, now string) error {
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
	now := time.Now()
	return scanProblem(s.db.QueryRow(`
UPDATE problems SET status = ?,
	solved_at = CASE WHEN ? = 'Solved' THEN COALESCE(NULLIF(solved_at, ''), ?) ELSE '' END,
	updated_at = ? WHERE key = ? RETURNING `+problemColumns,
		status, status, now.Format(time.RFC3339), now.UTC().Format(time.RFC3339Nano), key))
}

func (s *Store) UpdateProblemDetails(key, notes, deadline string, timeMinutes int, status string) (model.Problem, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.Problem{}, err
	}
	defer tx.Rollback()
	cur, err := getProblem(tx, key)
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
	if timeMinutes < cur.TimeMinutes {
		var logged int
		err := tx.QueryRow(`SELECT COALESCE(SUM(minutes), 0) FROM study_sessions WHERE kind = 'problem' AND ref_key = ?`, key).Scan(&logged)
		if err != nil {
			return model.Problem{}, err
		}
		if timeMinutes < logged {
			return model.Problem{}, fmt.Errorf("%d minutes are linked to study sessions. Delete the relevant sessions from the dashboard to reduce this total", logged)
		}
	}
	solvedAt := cur.SolvedAt
	if status == model.StatusSolved {
		if solvedAt == "" {
			solvedAt = time.Now().Format(time.RFC3339)
		}
	} else if cur.Status == model.StatusSolved {
		solvedAt = ""
	}
	now := time.Now()
	deadline = strings.TrimSpace(deadline)
	deadlineAuto := cur.DeadlineAuto && deadline == cur.Deadline
	updated, err := scanProblem(tx.QueryRow(`
UPDATE problems SET notes = ?, deadline = ?, deadline_auto = ?, time_minutes = ?, status = ?, solved_at = ?, updated_at = ?
WHERE key = ? RETURNING `+problemColumns,
		notes, deadline, deadlineAuto, timeMinutes, status, solvedAt, now.UTC().Format(time.RFC3339Nano), key))
	if err != nil {
		return model.Problem{}, err
	}
	if delta := timeMinutes - cur.TimeMinutes; delta > 0 {
		if _, err := insertStudySession(tx, model.StudySession{
			Kind: model.TimerKindProblem, RefKey: key, Title: cur.Name, Minutes: delta,
			StudyDate: now.Format("2006-01-02"), Notes: "Problem time update",
		}); err != nil {
			return model.Problem{}, err
		}
	}
	return updated, tx.Commit()
}

func (s *Store) AddProblemTime(key string, addMinutes int, markSolved bool) (model.Problem, error) {
	return addProblemTime(s.db, key, addMinutes, markSolved)
}

func addProblemTime(query rowQuerier, key string, addMinutes int, markSolved bool) (model.Problem, error) {
	now := time.Now()
	return scanProblem(query.QueryRow(`
UPDATE problems SET time_minutes = time_minutes + ?,
	status = CASE WHEN ? THEN 'Solved' ELSE status END,
	solved_at = CASE WHEN ? THEN COALESCE(NULLIF(solved_at, ''), ?) ELSE solved_at END,
	updated_at = ? WHERE key = ? RETURNING `+problemColumns,
		max(0, addMinutes), markSolved, markSolved, now.Format(time.RFC3339), now.UTC().Format(time.RFC3339Nano), key))
}

func (s *Store) ApplyOfflineProblemStatus(key, status, solvedAt, updatedAt string) (bool, error) {
	now := time.Now()
	result, err := s.db.Exec(`
UPDATE problems SET status = ?,
	solved_at = CASE WHEN ? = 'Solved' THEN COALESCE(NULLIF(?, ''), NULLIF(solved_at, ''), ?) ELSE '' END,
	updated_at = COALESCE(NULLIF(?, ''), ?)
WHERE key = ? AND (? = '' OR updated_at = '' OR julianday(?) > julianday(updated_at))`,
		status, status, solvedAt, now.Format(time.RFC3339), updatedAt, now.UTC().Format(time.RFC3339Nano),
		key, updatedAt, updatedAt)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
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

// ScheduleDeadlines reads and writes the plan in one transaction so a manual
// edit or a status change cannot be overwritten using an outdated snapshot.
func (s *Store) ScheduleDeadlines(cfg model.Settings, seed string, mode planner.ScheduleMode, now time.Time) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	count, err := scheduleDeadlines(tx, cfg, seed, mode, now)
	if err != nil {
		return 0, err
	}
	return count, tx.Commit()
}

func scheduleDeadlines(tx *sql.Tx, cfg model.Settings, seed string, mode planner.ScheduleMode, now time.Time) (int, error) {
	pending, err := listProblems(tx, selectPendingProblems, model.StatusTodo, model.StatusDoing)
	if err != nil {
		return 0, err
	}
	deadlines := planner.PlanDeadlines(pending, cfg, seed, mode, now)
	if len(deadlines) == 0 {
		return 0, nil
	}

	stmt, err := tx.Prepare(`UPDATE problems SET deadline = ?, deadline_auto = 1, updated_at = ? WHERE key = ?`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	updatedAt := time.Now().UTC().Format(time.RFC3339Nano)
	for key, dl := range deadlines {
		if _, err := stmt.Exec(dl, updatedAt, key); err != nil {
			return 0, err
		}
	}
	return len(deadlines), nil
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

	now := time.Now().UTC().Format(time.RFC3339Nano)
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

// ReconcileSyncedProblems corrects statuses and updates the schedule together.
func (s *Store) ReconcileSyncedProblems(solvedTimes map[string]string, revertKeys []string, cfg model.Settings, seed string, now time.Time) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	updatedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if len(solvedTimes) > 0 {
		stmt, err := tx.Prepare(`UPDATE problems SET status = ?, solved_at = ?, updated_at = ? WHERE key = ?`)
		if err != nil {
			return 0, err
		}
		defer stmt.Close()
		for key, solvedAt := range solvedTimes {
			if _, err := stmt.Exec(model.StatusSolved, solvedAt, updatedAt, key); err != nil {
				return 0, err
			}
		}
	}
	if len(revertKeys) > 0 {
		stmt, err := tx.Prepare(`UPDATE problems SET status = ?, solved_at = '', updated_at = ? WHERE key = ?`)
		if err != nil {
			return 0, err
		}
		defer stmt.Close()
		for _, key := range revertKeys {
			if _, err := stmt.Exec(model.StatusTodo, updatedAt, key); err != nil {
				return 0, err
			}
		}
	}

	mode := planner.ScheduleNew
	if cfg.PlanMode == model.PlanModeReplanAll {
		mode = planner.ScheduleAll
	} else if len(solvedTimes) > 0 {
		mode = planner.ScheduleRefill
	}
	count, err := scheduleDeadlines(tx, cfg, seed, mode, now)
	if err != nil {
		return 0, err
	}
	return count, tx.Commit()
}
