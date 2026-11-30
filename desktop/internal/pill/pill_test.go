package pill

import (
	"sync"
	"testing"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

type driverCall struct {
	op    string
	state State
}

type fakeDriver struct {
	mu    sync.Mutex
	calls []driverCall
}

func (f *fakeDriver) Show(st State) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, driverCall{op: "show", state: st})
	return nil
}

func (f *fakeDriver) Update(st State) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, driverCall{op: "update", state: st})
}

func (f *fakeDriver) Hide() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, driverCall{op: "hide"})
}

func (f *fakeDriver) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, driverCall{op: "stop"})
}

func (f *fakeDriver) popCalls() []driverCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]driverCall(nil), f.calls...)
	f.calls = nil
	return out
}

func TestStateFromSnapshotAndEqual(t *testing.T) {
	idle := StateFromSnapshot(model.TimerSnapshot{}, true, "LIGHT", "bad_pos")
	if idle.ClockText != "00:00" || idle.Running || idle.Paused || idle.Pulse ||
		idle.Theme != "light" || idle.Position != PosTopCenter {
		t.Fatalf("unexpected idle state: %+v", idle)
	}

	paused := StateFromSnapshot(model.TimerSnapshot{
		Key: "2042#C", ClockText: "12:30", ElapsedMs: 42000, Running: false, Mode: "down", Progress: 1.4, Overtime: true,
	}, true, "dark", PosTopLeft)
	if !paused.Paused || paused.Running || paused.Mode != "down" || paused.Progress != 1 || paused.Pulse ||
		paused.Position != PosTopLeft {
		t.Fatalf("unexpected paused state: %+v", paused)
	}

	overRunA := StateFromSnapshot(model.TimerSnapshot{
		Key: "2042#C", ClockText: "+03:10", Running: true, Overtime: true, Mode: "down", Progress: 1.0,
	}, true, "dark", PosTopRight)
	overRunB := StateFromSnapshot(model.TimerSnapshot{
		Key: "2042#C", ClockText: "+03:10", Running: true, Overtime: true, Mode: "down", Progress: 1.0,
	}, true, "dark", PosTopRight)
	if !overRunA.Pulse || !overRunA.Equal(overRunB) {
		t.Fatalf("expected overtime pulse preserved and equal: %+v vs %+v", overRunA, overRunB)
	}

	overRunB.Pulse = false
	if overRunA.Equal(overRunB) {
		t.Fatal("expected pulse flip to mark states unequal")
	}

	subJitterA := State{ClockText: "10:00", Running: true, Mode: "down", Progress: 0.501, Theme: "dark", Position: PosTopCenter}
	subJitterB := State{ClockText: "10:00", Running: true, Mode: "down", Progress: 0.504, Theme: "dark", Position: PosTopCenter}
	if !subJitterA.Equal(subJitterB) {
		t.Fatal("expected sub-1% progress change to deduplicate")
	}
}

func TestPillDimensionsAndOrigin(t *testing.T) {
	if w, h := PillDimensions("24:15"); w != 104 || h != 28 {
		t.Fatalf("expected 104x28 for 24:15, got %dx%d", w, h)
	}
	if w, h := PillDimensions("+03:10"); w != 118 || h != 28 {
		t.Fatalf("expected 118x28 for +03:10, got %dx%d", w, h)
	}
	if w, h := PillDimensions("+01:12:04"); w != 132 || h != 28 {
		t.Fatalf("expected 132x28 for +01:12:04, got %dx%d", w, h)
	}

	if x, y := PillOrigin(0, 0, 1920, 104, PosTopCenter); x != 908 || y != 8 {
		t.Fatalf("top_center workY=0: got (%d,%d), want (908,8)", x, y)
	}
	if x, y := PillOrigin(100, 28, 1600, 104, PosTopLeft); x != 112 || y != 36 {
		t.Fatalf("top_left workY=28: got (%d,%d), want (112,36)", x, y)
	}
	if x, y := PillOrigin(0, 28, 1440, 118, PosTopRight); x != 1310 || y != 36 {
		t.Fatalf("top_right workY=28: got (%d,%d), want (1310,36)", x, y)
	}
}

func TestRenderBGRAGlassAndPremultipliedInvariant(t *testing.T) {
	cases := []State{
		{ClockText: "24:15", Running: true, Mode: "down", Progress: 0.65, Theme: "dark", Position: PosTopCenter},
		{ClockText: "12:04", Paused: true, Mode: "up", Theme: "light", Position: PosTopLeft},
		{ClockText: "+03:10", Running: true, Overtime: true, Pulse: true, Mode: "down", Progress: 1.0, Theme: "dark", Position: PosTopRight},
		{ClockText: "00:00", Theme: "dark", Position: PosTopCenter},
	}

	for _, st := range cases {
		buf, w, h := RenderBGRA(st)
		if len(buf) != w*h*4 {
			t.Fatalf("unexpected buffer len %d for %dx%d", len(buf), w, h)
		}
		// Outer corner outside rounded cap must be completely transparent.
		if buf[3] != 0 {
			t.Fatalf("expected transparent corner (0,0), got alpha=%d for %+v", buf[3], st)
		}
		// Glass interior top-center pixel must be genuinely see-through translucent, not opaque or invisible.
		midIdx := (4*w + w/2) * 4
		if buf[midIdx+3] == 0 || buf[midIdx+3] > 180 {
			t.Fatalf("expected translucent interior alpha in (0, 180] at (mid,4), got %d for %+v", buf[midIdx+3], st)
		}

		// Verify strict premultiplied BGRA invariant on every pixel & presence of bright content pixels.
		nonZeroPixels := 0
		for i := 0; i < len(buf); i += 4 {
			b, g, r, a := buf[i], buf[i+1], buf[i+2], buf[i+3]
			if b > a || g > a || r > a {
				t.Fatalf("premultiplied alpha violated at byte %d: BGRA=(%d,%d,%d,%d)", i, b, g, r, a)
			}
			if a > 0 {
				nonZeroPixels++
			}
		}
		if nonZeroPixels == 0 {
			t.Fatalf("rendered completely empty buffer for %+v", st)
		}
	}
}

func TestControllerLifecycleAndDeduplication(t *testing.T) {
	drv := &fakeDriver{}
	ctrl := newControllerWithDriver(drv, true)

	// Before Start(), config/updates must not invoke the driver.
	ctrl.SetTheme("light")
	ctrl.SetPosition(PosTopRight)
	ctrl.SetEnabled(true)
	ctrl.Update(model.TimerSnapshot{Key: "2042#C", ClockText: "10:00", Running: true}, false)
	if calls := drv.popCalls(); len(calls) != 0 {
		t.Fatalf("expected 0 driver calls before Start(), got %+v", calls)
	}

	// Start() spawns/shows immediately if already enabled.
	ctrl.Start()
	calls := drv.popCalls()
	if len(calls) != 1 || calls[0].op != "show" || calls[0].state.Theme != "light" ||
		calls[0].state.Position != PosTopRight || calls[0].state.ClockText != "10:00" {
		t.Fatalf("expected initial show on Start(), got %+v", calls)
	}

	// Identical snapshot deduplicates cleanly.
	ctrl.Update(model.TimerSnapshot{Key: "2042#C", ClockText: "10:00", Running: true}, false)
	if calls := drv.popCalls(); len(calls) != 0 {
		t.Fatalf("expected unchanged snapshot deduplicated, got %+v", calls)
	}

	// Clock or theme change forwards update.
	ctrl.Update(model.TimerSnapshot{Key: "2042#C", ClockText: "10:01", Running: true}, false)
	ctrl.SetTheme("dark")
	calls = drv.popCalls()
	if len(calls) != 2 || calls[0].op != "update" || calls[0].state.ClockText != "10:01" ||
		calls[1].op != "update" || calls[1].state.Theme != "dark" {
		t.Fatalf("expected clock and theme updates, got %+v", calls)
	}

	// Disabling hides, re-enabling shows fresh.
	ctrl.SetEnabled(false)
	ctrl.SetEnabled(true)
	calls = drv.popCalls()
	if len(calls) != 2 || calls[0].op != "hide" || calls[1].op != "show" {
		t.Fatalf("expected hide then show on toggle, got %+v", calls)
	}

	// Stop() stops cleanly and suppresses further updates.
	ctrl.Stop()
	ctrl.Update(model.TimerSnapshot{Key: "2042#C", ClockText: "10:02", Running: true}, false)
	calls = drv.popCalls()
	if len(calls) != 1 || calls[0].op != "stop" {
		t.Fatalf("expected single stop call, got %+v", calls)
	}
}
