package notify

import "testing"

func TestNormalizeNotification(t *testing.T) {
	title, body := normalizeNotification("  ", "  hello world  ")
	if title != "Upsolve Tracker" || body != "hello world" {
		t.Fatalf("unexpected normalization: title=%q body=%q", title, body)
	}

	title, body = normalizeNotification("  Timer Finished ", " Countdown complete ")
	if title != "Timer Finished" || body != "Countdown complete" {
		t.Fatalf("unexpected normalization: title=%q body=%q", title, body)
	}
}
