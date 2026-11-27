package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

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
