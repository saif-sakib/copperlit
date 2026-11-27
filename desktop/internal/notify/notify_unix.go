//go:build !windows

package notify

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func sendPlatform(title, body string) {
	switch runtime.GOOS {
	case "linux":
		if path, err := exec.LookPath("notify-send"); err == nil {
			_ = exec.Command(path, "-a", "Upsolve Tracker", title, body).Start()
		}
	case "darwin":
		if path, err := exec.LookPath("osascript"); err == nil {
			esc := func(s string) string {
				s = strings.ReplaceAll(s, `\`, `\\`)
				return strings.ReplaceAll(s, `"`, `\"`)
			}
			script := `display notification "` + esc(body) + `" with title "` + esc(title) + `"`
			_ = exec.Command(path, "-e", script).Start()
		}
	}
}

func playAlertSoundPlatform() {
	switch runtime.GOOS {
	case "linux":
		if path, err := exec.LookPath("canberra-gtk-play"); err == nil {
			_ = exec.Command(path, "-i", "complete").Start()
			return
		}
		if path, err := exec.LookPath("paplay"); err == nil {
			for _, candidate := range []string{
				"/usr/share/sounds/freedesktop/stereo/complete.oga",
				"/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga",
			} {
				if _, statErr := os.Stat(candidate); statErr == nil {
					_ = exec.Command(path, candidate).Start()
					return
				}
			}
		}
	case "darwin":
		if path, err := exec.LookPath("afplay"); err == nil {
			_ = exec.Command(path, "/System/Library/Sounds/Glass.aiff").Start()
		}
	}
}
