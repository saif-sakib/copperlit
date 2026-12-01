package tray

import (
	"testing"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestAvailableTimerActions(t *testing.T) {
	tests := []struct {
		name string
		snap model.TimerSnapshot
		want timerActions
	}{
		{"no target", model.TimerSnapshot{}, timerActions{}},
		{"ready topic", model.TimerSnapshot{Kind: model.TimerKindTopic, Key: "topic"}, timerActions{toggle: true}},
		{"ready problem", model.TimerSnapshot{Kind: model.TimerKindProblem, Key: "problem"}, timerActions{toggle: true, solve: true}},
		{"just started", model.TimerSnapshot{Kind: model.TimerKindTopic, Key: "topic", Running: true}, timerActions{toggle: true, reset: true}},
		{"under save limit", model.TimerSnapshot{Kind: model.TimerKindProblem, Key: "problem", TotalMs: 29_999}, timerActions{toggle: true, solve: true, reset: true}},
		{"at save limit", model.TimerSnapshot{Kind: model.TimerKindTopic, Key: "topic", Running: true, TotalMs: 30_000}, timerActions{toggle: true, save: true, reset: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := availableTimerActions(tt.snap); got != tt.want {
				t.Fatalf("available actions = %+v, want %+v", got, tt.want)
			}
		})
	}
}
