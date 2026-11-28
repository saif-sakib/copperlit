package model

import "time"

const (
	RoutineStudy   = "study"
	RoutineSolves  = "solves"
	RoutineProblem = "problem"
	RoutineTask    = "task"
)

type RoutineGoal struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	RefKey    string `json:"refKey"`
	Target    int    `json:"target"`
	Minimum   int    `json:"minimum"`
	StartDate string `json:"startDate"`
	Weekdays  int    `json:"weekdays"` // 0 for one-time goals. Sunday is the lowest bit.
}

func (g RoutineGoal) IsScheduled(day time.Time) bool {
	date := day.Format(time.DateOnly)
	if g.Weekdays == 0 {
		return g.StartDate == date
	}
	return date >= g.StartDate && g.Weekdays&(1<<day.Weekday()) != 0
}

type RoutineItem struct {
	RoutineGoal
	Progress      int  `json:"progress"`
	EffectiveGoal int  `json:"effectiveGoal"`
	Skipped       bool `json:"skipped"`
	MissingTarget bool `json:"missingTarget"`
}

type RoutineDay struct {
	Date       string        `json:"date"`
	MinimumDay bool          `json:"minimumDay"`
	Items      []RoutineItem `json:"items"`
	Goals      []RoutineGoal `json:"goals"`
}

type RoutineCheckIn struct {
	GoalID string `json:"goalId"`
	Date   string `json:"date"`
	Action string `json:"action"`
}

type RoutineBackup struct {
	Goals       []RoutineGoal    `json:"goals,omitempty"`
	CheckIns    []RoutineCheckIn `json:"checkIns,omitempty"`
	MinimumDays []string         `json:"minimumDays,omitempty"`
}

// ParseSolvedTime also accepts the local date and time formats from Sheets imports.
func ParseSolvedTime(raw string, loc *time.Location) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.In(loc), true
	}
	for _, layout := range []string{time.DateTime, "2006-01-02 15:04", time.DateOnly} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
