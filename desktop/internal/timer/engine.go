package timer

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

const OvertimeReminderIntervalMs int64 = 30 * 60 * 1000

type Engine struct {
	mu             sync.Mutex
	state          model.TimerState
	problemName    string
	category       string
	color          string
	problemRating  int
	overtimeAlerts int
	maxRev         int64
}

func overtimeBucket(totalMs, limitMs int64) int {
	if totalMs < limitMs {
		return 0
	}
	return 1 + int((totalMs-limitMs)/OvertimeReminderIntervalMs)
}

func NewEngine() *Engine {
	return &Engine{
		state: model.TimerState{
			Kind:     model.TimerKindProblem,
			Mode:     "up",
			LimitMin: 30,
		},
	}
}

func normalizeKind(kind string) string {
	if kind == model.TimerKindTopic {
		return model.TimerKindTopic
	}
	return model.TimerKindProblem
}

func (e *Engine) Restore(st *model.TimerState, name, category, color string, rating int, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if st == nil {
		e.state = model.TimerState{Kind: model.TimerKindProblem, Mode: "up", LimitMin: 30}
		e.problemName = ""
		e.category = ""
		e.color = ""
		e.problemRating = 0
		e.overtimeAlerts = 0
		return
	}
	kind := normalizeKind(st.Kind)
	mode := st.Mode
	if mode != "down" {
		mode = "up"
	}
	limit := st.LimitMin
	if limit < 1 || limit > 300 {
		limit = 30
	}
	if category == "" && kind == model.TimerKindProblem {
		category = "Codeforces"
	}
	if color == "" && kind == model.TimerKindProblem {
		color = "#f59e0b"
	}
	e.state = model.TimerState{
		Kind:      kind,
		Key:       st.Key,
		ElapsedMs: maxInt64(0, st.ElapsedMs),
		StartedAt: copyPtr(st.StartedAt),
		Mode:      mode,
		LimitMin:  limit,
		Rev:       maxInt64(0, st.Rev),
		UpdatedAt: st.UpdatedAt,
		UpdatedBy: st.UpdatedBy,
	}
	if st.Rev > e.maxRev {
		e.maxRev = st.Rev
	}
	e.problemName = name
	e.category = category
	e.color = color
	e.problemRating = rating
	if mode == "down" {
		e.overtimeAlerts = overtimeBucket(e.totalMsLocked(now), int64(limit)*60000)
	} else {
		e.overtimeAlerts = 0
	}
}

func (e *Engine) Select(key, name string, rating int) error {
	return e.SelectTarget(model.TimerKindProblem, key, name, "Codeforces", "#f59e0b", rating)
}

func (e *Engine) SelectTarget(kind, key, name, category, color string, rating int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	kind = normalizeKind(kind)
	if e.state.StartedAt != nil && e.state.Key != "" && (e.state.Key != key || e.state.Kind != kind) {
		return errors.New("pause or save the running timer before switching tasks")
	}
	if e.state.Key != key || e.state.Kind != kind {
		e.state.ElapsedMs = 0
		e.state.StartedAt = nil
		e.overtimeAlerts = 0
	}
	e.state.Kind = kind
	e.state.Key = key
	e.problemName = name
	e.category = category
	e.color = color
	e.problemRating = rating
	return nil
}

func (e *Engine) UpdateProblemMeta(key, name string, rating int) {
	e.UpdateTargetMeta(model.TimerKindProblem, key, name, "Codeforces", "#f59e0b", rating)
}

func (e *Engine) UpdateTargetMeta(kind, key, name, category, color string, rating int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	kind = normalizeKind(kind)
	if e.state.Key == key && normalizeKind(e.state.Kind) == kind {
		e.problemName = name
		e.category = category
		e.color = color
		e.problemRating = rating
	}
}

func (e *Engine) Toggle(now time.Time) (running bool, key string, st model.TimerState) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Key == "" {
		return false, "", e.stateCopyLocked()
	}
	if e.state.StartedAt != nil {
		e.state.ElapsedMs += maxInt64(0, now.UnixMilli()-*e.state.StartedAt)
		e.state.StartedAt = nil
		return false, e.state.Key, e.stateCopyLocked()
	}
	ms := now.UnixMilli()
	e.state.StartedAt = &ms
	return true, e.state.Key, e.stateCopyLocked()
}

func (e *Engine) Reset() model.TimerState {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.state.ElapsedMs = 0
	e.state.StartedAt = nil
	e.overtimeAlerts = 0
	return e.stateCopyLocked()
}

func (e *Engine) SetMode(mode string, now time.Time) model.TimerState {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mode != "down" {
		mode = "up"
	}
	e.state.Mode = mode
	if mode == "down" {
		e.overtimeAlerts = overtimeBucket(e.totalMsLocked(now), int64(e.state.LimitMin)*60000)
	} else {
		e.overtimeAlerts = 0
	}
	return e.stateCopyLocked()
}

func (e *Engine) SetLimit(limitMin int, now time.Time) model.TimerState {
	e.mu.Lock()
	defer e.mu.Unlock()
	if limitMin < 1 {
		limitMin = 1
	} else if limitMin > 300 {
		limitMin = 300
	}
	e.state.LimitMin = limitMin
	if e.state.Mode == "down" {
		e.overtimeAlerts = overtimeBucket(e.totalMsLocked(now), int64(limitMin)*60000)
	} else {
		e.overtimeAlerts = 0
	}
	return e.stateCopyLocked()
}

func (e *Engine) ConsumeForSave(now time.Time, allowZero bool) (key string, minutes int, err error) {
	_, key, _, _, _, minutes, err = e.ConsumeTargetForSave(now, allowZero)
	return key, minutes, err
}

func (e *Engine) ConsumeTargetForSave(now time.Time, allowZero bool) (kind, key, title, category, color string, minutes int, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	minutes, err = e.minutesForSaveLocked(now, allowZero)
	if err != nil {
		return normalizeKind(e.state.Kind), e.state.Key, e.problemName, e.category, e.color, 0, err
	}
	kind = normalizeKind(e.state.Kind)
	key = e.state.Key
	title = e.problemName
	category = e.category
	color = e.color
	e.state.ElapsedMs = 0
	e.state.StartedAt = nil
	e.overtimeAlerts = 0
	return kind, key, title, category, color, minutes, nil
}

// Save commits the next timer state together with the study session before replacing the running timer.
func (e *Engine) Save(now time.Time, markSolved bool, deviceID string, commit func(model.TimerState, int, bool) error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	next := e.stateCopyLocked()
	markSolved = markSolved && next.Kind != model.TimerKindTopic
	minutes, err := e.minutesForSaveLocked(now, markSolved)
	if err != nil {
		return err
	}
	next.ElapsedMs, next.StartedAt = 0, nil
	next.Rev = max(e.state.Rev, e.maxRev) + 1
	next.UpdatedAt, next.UpdatedBy = now.UTC().Format(time.RFC3339Nano), deviceID
	if err := commit(next, minutes, markSolved); err != nil {
		return err
	}
	e.state, e.maxRev = next, next.Rev
	e.overtimeAlerts = 0
	return nil
}

func (e *Engine) minutesForSaveLocked(now time.Time, allowZero bool) (int, error) {
	if e.state.Key == "" {
		return 0, errors.New("nothing loaded in timer")
	}
	total := e.totalMsLocked(now)
	minutes := int(math.Round(float64(total) / 60000.0))
	if !allowZero && minutes == 0 {
		return 0, fmt.Errorf("less than 30 seconds elapsed (%s) — keep timing or Reset", FormatClock(total))
	}
	return minutes, nil
}

func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state.StartedAt != nil
}

func (e *Engine) CheckOvertime(now time.Time) (bool, model.TimerSnapshot) {
	fired, _, _, snap := e.CheckOvertimeAlert(now)
	return fired, snap
}

func (e *Engine) CheckOvertimeAlert(now time.Time) (fired bool, reminder bool, overtimeMin int, snap model.TimerSnapshot) {
	e.mu.Lock()
	defer e.mu.Unlock()
	snap = e.snapshotLocked(now)
	if e.state.Mode == "down" && e.state.StartedAt != nil {
		limitMs := int64(e.state.LimitMin) * 60000
		bucket := overtimeBucket(snap.TotalMs, limitMs)
		if bucket > e.overtimeAlerts {
			e.overtimeAlerts = bucket
			if bucket == 1 {
				return true, false, 0, snap
			}
			return true, true, int((snap.TotalMs - limitMs) / 60000), snap
		}
	}
	return false, false, 0, snap
}

func (e *Engine) Snapshot(now time.Time) model.TimerSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked(now)
}

func (e *Engine) State() model.TimerState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.stateCopyLocked()
}

// Touch updates timer sync revisions and timestamps on explicit user timer mutations.
func (e *Engine) Touch(now time.Time, deviceID string) model.TimerState {
	e.mu.Lock()
	defer e.mu.Unlock()
	nextRev := maxInt64(e.state.Rev, e.maxRev) + 1
	e.state.Rev = nextRev
	e.maxRev = nextRev
	e.state.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	e.state.UpdatedBy = deviceID
	return e.stateCopyLocked()
}

func (e *Engine) totalMsLocked(now time.Time) int64 {
	total := e.state.ElapsedMs
	if e.state.StartedAt != nil {
		total += maxInt64(0, now.UnixMilli()-*e.state.StartedAt)
	}
	return total
}

func (e *Engine) snapshotLocked(now time.Time) model.TimerSnapshot {
	total := e.totalMsLocked(now)
	limitMs := int64(e.state.LimitMin) * 60000
	overtime := false
	displayMs := total
	progress := 0.0

	if e.state.Mode == "down" {
		rem := limitMs - total
		if rem < 0 {
			overtime = true
			displayMs = -rem
			progress = 0
		} else {
			displayMs = rem
			if limitMs > 0 {
				progress = float64(rem) / float64(limitMs)
			}
		}
	} else {
		// 60-second sweep progress for visual tray feedback in stopwatch mode
		progress = float64(total%60000) / 60000.0
	}

	clock := FormatClock(displayMs)
	if overtime {
		clock = "+" + clock
	}

	return model.TimerSnapshot{
		Kind:          normalizeKind(e.state.Kind),
		Key:           e.state.Key,
		ProblemName:   e.problemName,
		Category:      e.category,
		Color:         e.color,
		ProblemRating: e.problemRating,
		ElapsedMs:     e.state.ElapsedMs,
		StartedAt:     copyPtr(e.state.StartedAt),
		Mode:          e.state.Mode,
		LimitMin:      e.state.LimitMin,
		Running:       e.state.StartedAt != nil,
		TotalMs:       total,
		DisplayMs:     displayMs,
		Overtime:      overtime,
		Progress:      progress,
		ClockText:     clock,
	}
}

func (e *Engine) stateCopyLocked() model.TimerState {
	return model.TimerState{
		Kind:      normalizeKind(e.state.Kind),
		Key:       e.state.Key,
		ElapsedMs: e.state.ElapsedMs,
		StartedAt: copyPtr(e.state.StartedAt),
		Mode:      e.state.Mode,
		LimitMin:  e.state.LimitMin,
		Rev:       e.state.Rev,
		UpdatedAt: e.state.UpdatedAt,
		UpdatedBy: e.state.UpdatedBy,
	}
}

func FormatClock(ms int64) string {
	s := maxInt64(0, ms/1000)
	h := s / 3600
	m := (s % 3600) / 60
	sec := s % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func copyPtr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}
