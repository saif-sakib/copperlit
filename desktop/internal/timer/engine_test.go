package timer

import (
	"errors"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestEngineCountdownOvertimeSingleFireAndSave(t *testing.T) {
	eng := NewEngine()
	if err := eng.Select("2042#C", "Competitive Fishing", 1800); err != nil {
		t.Fatalf("Select: %v", err)
	}

	base := time.Unix(1700000000, 0)
	eng.SetMode("down", base)
	eng.SetLimit(25, base)

	running, key, _ := eng.Toggle(base)
	if !running || key != "2042#C" {
		t.Fatalf("expected running on 2042#C, got running=%v key=%q", running, key)
	}

	// Cannot switch while running
	if err := eng.Select("2042#D", "Other", 2000); err == nil {
		t.Fatal("expected error switching problems while running")
	}

	// Halfway through 25m countdown
	mid := base.Add(12*time.Minute + 30*time.Second)
	fired, snap := eng.CheckOvertime(mid)
	if fired || snap.Overtime || snap.ClockText != "12:30" {
		t.Fatalf("unexpected mid snapshot: fired=%v snap=%+v", fired, snap)
	}
	if snap.Progress < 0.49 || snap.Progress > 0.51 {
		t.Fatalf("expected ~0.5 progress, got %v", snap.Progress)
	}

	// Cross 25m -> triggers once
	over1 := base.Add(25*time.Minute + 5*time.Second)
	fired, snap = eng.CheckOvertime(over1)
	if !fired || !snap.Overtime || snap.ClockText != "+00:05" {
		t.Fatalf("expected first overtime trigger, got fired=%v snap=%+v", fired, snap)
	}

	// Subsequent check does not re-trigger
	over2 := base.Add(26 * time.Minute)
	fired2, snap2 := eng.CheckOvertime(over2)
	if fired2 || snap2.ClockText != "+01:00" {
		t.Fatalf("expected no duplicate fire at +01:00, got fired=%v snap=%+v", fired2, snap2)
	}

	// Pause freezes time across future reads
	running, _, _ = eng.Toggle(over2)
	if running {
		t.Fatal("expected paused")
	}
	pausedAt26 := eng.Snapshot(over2)
	laterSnap := eng.Snapshot(over2.Add(5 * time.Minute))
	if laterSnap.TotalMs != pausedAt26.TotalMs || laterSnap.ClockText != pausedAt26.ClockText || laterSnap.Running {
		t.Fatalf("paused timer drifted! paused=%+v later=%+v", pausedAt26, laterSnap)
	}

	savedKey, mins, err := eng.ConsumeForSave(over2.Add(10*time.Minute), false)
	if err != nil || savedKey != "2042#C" || mins != 26 {
		t.Fatalf("expected 26m saved, got key=%q mins=%d err=%v", savedKey, mins, err)
	}
}

func TestEngineShortSavePreservesStateAndResetClears(t *testing.T) {
	eng := NewEngine()
	_ = eng.Select("100#C", "Test Problem", 1500)
	base := time.Unix(1700000000, 0)
	eng.Toggle(base)

	// 15s elapsed: saving with allowZero=false returns error and keeps running timer intact
	t15 := base.Add(15 * time.Second)
	if _, _, err := eng.ConsumeForSave(t15, false); err == nil {
		t.Fatal("expected error saving <30s with allowZero=false")
	}
	snap := eng.Snapshot(t15)
	if !snap.Running || snap.TotalMs != 15000 || snap.ClockText != "00:15" {
		t.Fatalf("ConsumeForSave(allowZero=false) mutated timer: %+v", snap)
	}

	// Reset clears everything cleanly
	eng.Reset()
	resetSnap := eng.Snapshot(t15.Add(2 * time.Minute))
	if resetSnap.Running || resetSnap.ElapsedMs != 0 || resetSnap.TotalMs != 0 || resetSnap.ClockText != "00:00" {
		t.Fatalf("Reset did not clear stopwatch: %+v", resetSnap)
	}
}

func TestEngineTopicSelectionAndConsume(t *testing.T) {
	eng := NewEngine()
	if err := eng.SelectTarget("topic", "topic:backend", "Backend Study", "Engineering", "#38bdf8", 0); err != nil {
		t.Fatalf("SelectTarget: %v", err)
	}
	base := time.Unix(1700000000, 0)
	eng.Toggle(base)
	kind, key, title, cat, col, mins, err := eng.ConsumeTargetForSave(base.Add(42*time.Minute), false)
	if err != nil {
		t.Fatalf("ConsumeTargetForSave: %v", err)
	}
	if kind != "topic" || key != "topic:backend" || title != "Backend Study" || cat != "Engineering" || col != "#38bdf8" || mins != 42 {
		t.Fatalf("unexpected topic consume: kind=%q key=%q title=%q cat=%q col=%q mins=%d", kind, key, title, cat, col, mins)
	}
	snap := eng.Snapshot(base.Add(42 * time.Minute))
	if snap.Kind != "topic" || snap.Key != "topic:backend" || snap.Running || snap.TotalMs != 0 {
		t.Fatalf("expected topic still loaded at 00:00, got %+v", snap)
	}

	touched := eng.Touch(base.Add(43*time.Minute), "pc-test1")
	if touched.UpdatedAt == "" || touched.UpdatedBy != "pc-test1" {
		t.Fatalf("expected Touch to populate UpdatedAt/UpdatedBy, got %+v", touched)
	}
	eng2 := NewEngine()
	eng2.Restore(&touched, "Backend Study", "Engineering", "#38bdf8", 0, base.Add(43*time.Minute))
	restored := eng2.State()
	if restored.UpdatedAt != touched.UpdatedAt || restored.UpdatedBy != "pc-test1" {
		t.Fatalf("expected Restore to preserve UpdatedAt/UpdatedBy, got %+v", restored)
	}
}

func TestEngineTouchMonotonicRevAcrossRestoreNil(t *testing.T) {
	eng := NewEngine()
	_ = eng.Select("2042#C", "Competitive Fishing", 1800)
	base := time.Unix(1700000000, 0)
	s1 := eng.Touch(base, "pc-a")
	if s1.Rev != 1 {
		t.Fatalf("expected Rev=1 on first touch, got %d", s1.Rev)
	}
	eng.Restore(&model.TimerState{Kind: model.TimerKindProblem, Key: "2042#C", Mode: "up", LimitMin: 30, Rev: 5}, "Competitive Fishing", "Codeforces", "#f59e0b", 1800, base)
	eng.Restore(nil, "", "", "", 0, base)
	_ = eng.SelectTarget(model.TimerKindTopic, "topic:backend", "Backend Study", "Engineering", "#38bdf8", 0)
	s2 := eng.Touch(base.Add(time.Second), "pc-a")
	if s2.Rev != 6 {
		t.Fatalf("expected monotonic Rev=6 after Restore(5)+Restore(nil), got %d", s2.Rev)
	}
}

func TestFailedTimerSaveKeepsRunningState(t *testing.T) {
	engine := NewEngine()
	base := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	if err := engine.Select("2042#C", "Test", 1500); err != nil {
		t.Fatal(err)
	}
	engine.Toggle(base)
	engine.Touch(base, "test")
	saveAt := base.Add(91 * time.Second)
	failure := errors.New("write failed")
	err := engine.Save(saveAt, true, "test", func(state model.TimerState, minutes int, solved bool) error {
		if state.StartedAt != nil || minutes != 2 || !solved {
			t.Fatalf("invalid proposed reset: %+v %d %t", state, minutes, solved)
		}
		return failure
	})
	snap := engine.Snapshot(saveAt)
	if !errors.Is(err, failure) || !snap.Running || snap.TotalMs != 91000 || engine.State().Rev != 1 {
		t.Fatalf("failed save changed timer: %+v, err=%v", snap, err)
	}
}
