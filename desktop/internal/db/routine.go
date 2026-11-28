package db

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

const routineColumns = "id, title, kind, ref_key, target, minimum, start_date, weekdays"
const routineInsert = "INSERT INTO routine_goals (" + routineColumns + ") VALUES (?, ?, ?, ?, ?, ?, ?, ?)"

func routineDate(date string) (time.Time, error) {
	day, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil || day.Format(time.DateOnly) != date {
		return time.Time{}, errors.New("choose a valid date")
	}
	return day, nil
}

func validateRoutineGoal(goal *model.RoutineGoal) error {
	goal.Title = strings.TrimSpace(goal.Title)
	goal.RefKey = strings.TrimSpace(goal.RefKey)
	if goal.Title == "" {
		return errors.New("enter a goal name")
	}
	if len([]rune(goal.Title)) > 120 {
		return errors.New("keep the goal name within 120 characters")
	}
	if _, err := routineDate(goal.StartDate); err != nil {
		return err
	}
	if goal.Weekdays < 0 || goal.Weekdays > 127 {
		return errors.New("choose valid repeat days")
	}
	switch goal.Kind {
	case model.RoutineStudy:
		if goal.Target < 1 || goal.Target > 1440 {
			return errors.New("enter a study target between 1 and 1440 minutes")
		}
	case model.RoutineSolves:
		goal.RefKey = ""
		if goal.Target < 1 || goal.Target > 999 {
			return errors.New("enter a target between 1 and 999 problems")
		}
	case model.RoutineProblem:
		goal.Target, goal.Minimum = 1, 0
	case model.RoutineTask:
		goal.RefKey, goal.Target, goal.Minimum = "", 1, 0
	default:
		return errors.New("choose a goal type")
	}
	if goal.Minimum < 0 || goal.Minimum >= goal.Target {
		return errors.New("the busy-day minimum must be smaller than the full target")
	}
	return nil
}

func scanRoutineGoal(row rowScanner) (model.RoutineGoal, error) {
	var goal model.RoutineGoal
	err := row.Scan(&goal.ID, &goal.Title, &goal.Kind, &goal.RefKey, &goal.Target, &goal.Minimum, &goal.StartDate, &goal.Weekdays)
	return goal, err
}

func listRoutineGoals(tx *sql.Tx) ([]model.RoutineGoal, error) {
	rows, err := tx.Query("SELECT " + routineColumns + " FROM routine_goals ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	goals := []model.RoutineGoal{}
	for rows.Next() {
		goal, err := scanRoutineGoal(rows)
		if err != nil {
			return nil, err
		}
		goals = append(goals, goal)
	}
	return goals, rows.Err()
}

func (s *Store) SaveRoutineGoal(goal model.RoutineGoal, newSubject string) (model.RoutineGoal, error) {
	if err := validateRoutineGoal(&goal); err != nil {
		return model.RoutineGoal{}, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return model.RoutineGoal{}, err
	}
	defer tx.Rollback()

	switch goal.Kind {
	case model.RoutineStudy:
		if newSubject = strings.TrimSpace(newSubject); newSubject != "" {
			if len([]rune(newSubject)) > 120 {
				return model.RoutineGoal{}, errors.New("keep the subject name within 120 characters")
			}
			topic, err := createStudyTopic(tx, newSubject, "Study", "")
			if err != nil {
				return model.RoutineGoal{}, err
			}
			goal.RefKey = topic.ID
		} else {
			var found bool
			err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM study_topics WHERE id = ? AND archived = 0)", goal.RefKey).Scan(&found)
			if err != nil {
				return model.RoutineGoal{}, err
			}
			if !found {
				return model.RoutineGoal{}, errors.New("choose or create a study subject")
			}
		}
	case model.RoutineProblem:
		var found bool
		err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM problems WHERE key = ?)", goal.RefKey).Scan(&found)
		if err != nil {
			return model.RoutineGoal{}, err
		}
		if !found {
			return model.RoutineGoal{}, errors.New("choose a problem from the tracker")
		}
	}

	if goal.ID == "" {
		goal.ID = rand.Text()
		_, err = tx.Exec(routineInsert, goal.ID, goal.Title, goal.Kind, goal.RefKey, goal.Target, goal.Minimum, goal.StartDate, goal.Weekdays)
	} else {
		var previousKind string
		if err := tx.QueryRow("SELECT kind FROM routine_goals WHERE id = ?", goal.ID).Scan(&previousKind); err != nil {
			return model.RoutineGoal{}, err
		}
		if previousKind != goal.Kind {
			if _, err := tx.Exec("DELETE FROM routine_check_ins WHERE goal_id = ?", goal.ID); err != nil {
				return model.RoutineGoal{}, err
			}
		}
		_, err = tx.Exec(`UPDATE routine_goals SET title = ?, kind = ?, ref_key = ?, target = ?, minimum = ?, start_date = ?, weekdays = ? WHERE id = ?`,
			goal.Title, goal.Kind, goal.RefKey, goal.Target, goal.Minimum, goal.StartDate, goal.Weekdays, goal.ID)
	}
	if err != nil {
		return model.RoutineGoal{}, err
	}
	return goal, tx.Commit()
}

func (s *Store) RemoveRoutineGoal(id string) error {
	_, err := s.db.Exec("DELETE FROM routine_goals WHERE id = ?", id)
	return err
}

func (s *Store) SetRoutineCheckIn(id, date, action string) error {
	day, err := routineDate(date)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	goal, err := scanRoutineGoal(tx.QueryRow("SELECT "+routineColumns+" FROM routine_goals WHERE id = ?", id))
	if err != nil {
		return err
	}
	if !goal.IsScheduled(day) {
		return errors.New("this goal is scheduled on another day")
	}
	switch {
	case action == "":
		_, err = tx.Exec("DELETE FROM routine_check_ins WHERE goal_id = ? AND day = ?", id, date)
	case action == "skip" || action == "done" && goal.Kind == model.RoutineTask:
		_, err = tx.Exec(`INSERT INTO routine_check_ins (goal_id, day, action) VALUES (?, ?, ?)
ON CONFLICT(goal_id, day) DO UPDATE SET action = excluded.action`, id, date, action)
	default:
		return errors.New("this goal tracks completion automatically")
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetRoutineMinimumDay(date string, enabled bool) error {
	if _, err := routineDate(date); err != nil {
		return err
	}
	if enabled {
		_, err := s.db.Exec("INSERT OR IGNORE INTO routine_minimum_days (day) VALUES (?)", date)
		return err
	}
	_, err := s.db.Exec("DELETE FROM routine_minimum_days WHERE day = ?", date)
	return err
}

func (s *Store) ReadRoutineDay(date string) (model.RoutineDay, error) {
	day, err := routineDate(date)
	if err != nil {
		return model.RoutineDay{}, err
	}
	result := model.RoutineDay{Date: date, Items: []model.RoutineItem{}}
	tx, err := s.db.Begin()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	result.Goals, err = listRoutineGoals(tx)
	if err != nil {
		return result, err
	}
	if len(result.Goals) == 0 {
		return result, nil
	}
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM routine_minimum_days WHERE day = ?)", date).Scan(&result.MinimumDay); err != nil {
		return result, err
	}

	var solves int
	countedSolves := false
	var studyMinutes map[string]int
	for _, goal := range result.Goals {
		if !goal.IsScheduled(day) {
			continue
		}
		entry := model.RoutineItem{RoutineGoal: goal, EffectiveGoal: goal.Target}
		if result.MinimumDay && goal.Minimum > 0 {
			entry.EffectiveGoal = goal.Minimum
		}
		var action string
		if err := tx.QueryRow(`SELECT COALESCE((SELECT action FROM routine_check_ins WHERE goal_id = ? AND day = ?), '')`, goal.ID, date).Scan(&action); err != nil {
			return result, err
		}
		entry.Skipped = action == "skip"
		switch goal.Kind {
		case model.RoutineStudy:
			if studyMinutes == nil {
				studyMinutes, err = countRoutineStudy(tx, date)
				if err != nil {
					return result, err
				}
			}
			entry.Progress = studyMinutes[goal.RefKey]
			var found bool
			err := tx.QueryRow(
				"SELECT EXISTS(SELECT 1 FROM study_topics WHERE id = ? AND archived = 0)", goal.RefKey,
			).Scan(&found)
			if err != nil {
				return result, err
			}
			entry.MissingTarget = !found
		case model.RoutineSolves:
			if !countedSolves {
				solves, err = countRoutineSolves(tx, day)
				if err != nil {
					return result, err
				}
				countedSolves = true
			}
			entry.Progress = solves
		case model.RoutineProblem:
			var status string
			err := tx.QueryRow("SELECT status FROM problems WHERE key = ?", goal.RefKey).Scan(&status)
			if errors.Is(err, sql.ErrNoRows) {
				entry.MissingTarget = true
			} else if err != nil {
				return result, err
			}
			if status == model.StatusSolved {
				entry.Progress = 1
			}
		case model.RoutineTask:
			entry.Progress = boolToInt(action == "done")
		}
		result.Items = append(result.Items, entry)
	}
	return result, nil
}

func countRoutineStudy(tx *sql.Tx, date string) (map[string]int, error) {
	rows, err := tx.Query(`
SELECT ref_key, SUM(minutes) FROM study_sessions
WHERE study_date = ? AND kind = 'topic' AND ref_key <> '' AND minutes > 0 GROUP BY ref_key`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	minutes := make(map[string]int)
	for rows.Next() {
		var key string
		var total int
		if err := rows.Scan(&key, &total); err != nil {
			return nil, err
		}
		minutes[key] = total
	}
	return minutes, rows.Err()
}

func countRoutineSolves(tx *sql.Tx, day time.Time) (int, error) {
	// Limit the indexed scan by the date prefix, then apply timezone and legacy parsing.
	rows, err := tx.Query(`
SELECT solved_at FROM problems WHERE status = 'Solved' AND solved_at >= ? AND solved_at < ?`,
		day.AddDate(0, 0, -2).Format(time.DateOnly), day.AddDate(0, 0, 3).Format(time.DateOnly))
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	date := day.Format(time.DateOnly)
	total := 0
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return 0, err
		}
		if stamp, ok := model.ParseSolvedTime(raw, day.Location()); ok && stamp.Format(time.DateOnly) == date {
			total++
		}
	}
	return total, rows.Err()
}

func (s *Store) ReadRoutineBackup() (model.RoutineBackup, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return model.RoutineBackup{}, err
	}
	defer tx.Rollback()
	var backup model.RoutineBackup
	backup.Goals, err = listRoutineGoals(tx)
	if err != nil {
		return backup, err
	}
	checks, err := tx.Query("SELECT goal_id, day, action FROM routine_check_ins ORDER BY goal_id, day")
	if err != nil {
		return backup, err
	}
	for checks.Next() {
		var entry model.RoutineCheckIn
		if err := checks.Scan(&entry.GoalID, &entry.Date, &entry.Action); err != nil {
			checks.Close()
			return backup, err
		}
		backup.CheckIns = append(backup.CheckIns, entry)
	}
	checks.Close()
	if err := checks.Err(); err != nil {
		return backup, err
	}

	minimumDays, err := tx.Query("SELECT day FROM routine_minimum_days ORDER BY day")
	if err != nil {
		return backup, err
	}
	defer minimumDays.Close()
	for minimumDays.Next() {
		var date string
		if err := minimumDays.Scan(&date); err != nil {
			return backup, err
		}
		backup.MinimumDays = append(backup.MinimumDays, date)
	}
	return backup, minimumDays.Err()
}

func (s *Store) RestoreRoutineBackup(backup model.RoutineBackup) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	added := int64(0)
	for _, goal := range backup.Goals {
		if goal.ID == "" {
			return 0, errors.New("a routine goal is missing its ID")
		}
		if err := validateRoutineGoal(&goal); err != nil {
			return 0, fmt.Errorf("routine goal %q: %w", goal.Title, err)
		}
		res, err := tx.Exec(routineInsert+" ON CONFLICT(id) DO NOTHING", goal.ID, goal.Title, goal.Kind, goal.RefKey, goal.Target, goal.Minimum, goal.StartDate, goal.Weekdays)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		added += n
	}

	for _, entry := range backup.CheckIns {
		if _, err := routineDate(entry.Date); err != nil {
			return 0, err
		}
		if entry.Action != "done" && entry.Action != "skip" {
			return 0, errors.New("a routine check-in has an invalid action")
		}
		res, err := tx.Exec(`INSERT INTO routine_check_ins (goal_id, day, action)
SELECT id, ?, ? FROM routine_goals WHERE id = ? AND (? = 'skip' OR kind = 'task')
ON CONFLICT(goal_id, day) DO NOTHING`, entry.Date, entry.Action, entry.GoalID, entry.Action)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		added += n
	}
	for _, date := range backup.MinimumDays {
		if _, err := routineDate(date); err != nil {
			return 0, err
		}
		res, err := tx.Exec("INSERT OR IGNORE INTO routine_minimum_days (day) VALUES (?)", date)
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		added += n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(added), nil
}
