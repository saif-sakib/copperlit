package tray

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestRenderPNGStates(t *testing.T) {
	states := []model.TimerSnapshot{
		{Mode: "up", Running: false},                                           // idle
		{Mode: "down", Running: true, Progress: 0.9, ClockText: "27:00"},       // countdown start
		{Mode: "down", Running: true, Progress: 0.4, ClockText: "12:00"},       // countdown mid
		{Mode: "down", Running: true, Progress: 0.1, ClockText: "03:00"},       // countdown low
		{Mode: "down", Running: true, Overtime: true, ClockText: "+01:05"},     // overtime
		{Mode: "up", Running: true, Progress: 0.5, ClockText: "05:30"},         // stopwatch
		{Mode: "down", Running: false, ElapsedMs: 60000, Progress: 0.8},        // paused
	}
	for i, s := range states {
		raw := renderPNG(s, i%2 == 0)
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("state %d png decode failed: %v", i, err)
		}
		if img.Bounds().Dx() != iconSize || img.Bounds().Dy() != iconSize {
			t.Fatalf("state %d unexpected size: %v", i, img.Bounds())
		}
	}
}

func TestWrapPNGAsICO(t *testing.T) {
	pngBytes := renderPNG(model.TimerSnapshot{Mode: "up"}, false)
	ico := wrapPNGAsICO(pngBytes, iconSize, iconSize)
	if len(ico) != 22+len(pngBytes) {
		t.Fatalf("unexpected ICO length: %d", len(ico))
	}
	if binary.LittleEndian.Uint16(ico[2:4]) != 1 || binary.LittleEndian.Uint32(ico[14:18]) != uint32(len(pngBytes)) {
		t.Fatalf("invalid ICO header")
	}
	ico256 := wrapPNGAsICO(pngBytes, 256, 256)
	if ico256[6] != 0 || ico256[7] != 0 {
		t.Fatalf("expected 0x0 ICO dimensions for 256x256, got %dx%d", ico256[6], ico256[7])
	}
}

func TestFormatTrayTextStates(t *testing.T) {
	// Idle / Reset clears tray title
	title, tip, status, play := formatTrayText(model.TimerSnapshot{
		Key: "2042#C", ProblemName: "Competitive Fishing", ClockText: "00:00",
	})
	if title != "" || play != "▶ Start Timer" || status != "Ready · Competitive Fishing" {
		t.Fatalf("unexpected idle formatting: title=%q tip=%q status=%q play=%q", title, tip, status, play)
	}

	// Running stopwatch
	title, tip, status, play = formatTrayText(model.TimerSnapshot{
		Key: "2042#C", ProblemName: "Competitive Fishing", Running: true, ClockText: "04:12",
	})
	if title != "04:12" || play != "⏸ Pause Timer" || status != "04:12 · Competitive Fishing" {
		t.Fatalf("unexpected running formatting: title=%q tip=%q status=%q play=%q", title, tip, status, play)
	}

	// Paused stopwatch shows explicit pause marker
	title, tip, status, play = formatTrayText(model.TimerSnapshot{
		Key: "2042#C", ProblemName: "Competitive Fishing", Running: false, ElapsedMs: 252000, ClockText: "04:12",
	})
	if title != "⏸ 04:12" || play != "▶ Resume Timer" || status != "Paused 04:12 · Competitive Fishing" {
		t.Fatalf("unexpected paused formatting: title=%q tip=%q status=%q play=%q", title, tip, status, play)
	}

	// Overtime countdown
	title, tip, _, play = formatTrayText(model.TimerSnapshot{
		Key: "2042#C", ProblemName: "Competitive Fishing", Running: true, Overtime: true, ClockText: "+01:05",
	})
	if title != "+01:05" || play != "⏸ Pause Timer" || tip != "Copperlit · +01:05 · Competitive Fishing (OVERTIME)" {
		t.Fatalf("unexpected overtime formatting: title=%q tip=%q play=%q", title, tip, play)
	}

	// Tooltip stays within Windows NOTIFYICONDATAW limit even with huge key/name
	longKey := ""
	for i := 0; i < 200; i++ {
		longKey += "X"
	}
	_, tip, _, _ = formatTrayText(model.TimerSnapshot{
		Key: longKey, ProblemName: "", Running: true, Overtime: true, ClockText: "+12:34",
	})
	if len([]rune(tip)) > 120 {
		t.Fatalf("expected tooltip <= 120 runes, got %d", len([]rune(tip)))
	}

	// Custom study topic formatting
	title, tip, status, play = formatTrayText(model.TimerSnapshot{
		Kind: "topic", Key: "topic:backend", ProblemName: "Backend Study", Running: true, ClockText: "18:30",
	})
	if title != "18:30" || status != "18:30 · Backend Study" || play != "⏸ Pause Timer" || tip == "" {
		t.Fatalf("unexpected topic formatting: title=%q tip=%q status=%q play=%q", title, tip, status, play)
	}
}

func TestPillMenuTitle(t *testing.T) {
	if got := pillMenuTitle(false); got != "Glass Pill" {
		t.Fatalf("pillMenuTitle(false) = %q, want %q", got, "Glass Pill")
	}
	if got := pillMenuTitle(true); got != "✓ Glass Pill" {
		t.Fatalf("pillMenuTitle(true) = %q, want %q", got, "✓ Glass Pill")
	}
}
