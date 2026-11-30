//go:build !windows

package notify

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var wavFileMu sync.Mutex

func sendPlatform(title, body string) {
	switch runtime.GOOS {
	case "linux":
		if path, err := exec.LookPath("notify-send"); err == nil {
			_ = startAndReap(path, "-a", "Copperlit", title, body)
		}
	case "darwin":
		if path, err := exec.LookPath("osascript"); err == nil {
			esc := func(s string) string {
				s = strings.ReplaceAll(s, `\`, `\\`)
				return strings.ReplaceAll(s, `"`, `\"`)
			}
			script := `display notification "` + esc(body) + `" with title "` + esc(title) + `"`
			_ = startAndReap(path, "-e", script)
		}
	}
}

func playSoundPlatform(kind SoundKind) bool {
	switch runtime.GOOS {
	case "linux":
		if wavPath, ok := ensureSoundWAVFile(kind); ok {
			for _, player := range [][]string{
				{"pw-play", wavPath},
				{"paplay", wavPath},
				{"aplay", "-q", wavPath},
			} {
				if startAndReap(player[0], player[1:]...) {
					return true
				}
			}
		}
		if path, err := exec.LookPath("paplay"); err == nil {
			for _, candidate := range []string{
				"/usr/share/sounds/freedesktop/stereo/complete.oga",
				"/usr/share/sounds/freedesktop/stereo/alarm-clock-elapsed.oga",
			} {
				if _, statErr := os.Stat(candidate); statErr == nil {
					if startAndReap(path, candidate) {
						return true
					}
				}
			}
		}
		if startAndReap("canberra-gtk-play", "-i", "complete") {
			return true
		}
	case "darwin":
		if wavPath, ok := ensureSoundWAVFile(kind); ok {
			if startAndReap("afplay", wavPath) {
				return true
			}
		}
		if startAndReap("afplay", "/System/Library/Sounds/Glass.aiff") {
			return true
		}
	}
	return false
}

func startAndReap(name string, args ...string) bool {
	path, err := exec.LookPath(name)
	if err != nil {
		return false
	}
	cmd := exec.Command(path, args...)
	if err := cmd.Start(); err != nil {
		return false
	}
	go func() {
		_ = cmd.Wait()
	}()
	return true
}

func ensureSoundWAVFile(kind SoundKind) (string, bool) {
	data := wavBytes(kind)
	if len(data) == 0 {
		return "", false
	}
	wavFileMu.Lock()
	defer wavFileMu.Unlock()

	target := filepath.Join(os.TempDir(), fmt.Sprintf("copperlit-sound-%d-%s-v1.wav", os.Getuid(), kind))
	if info, err := os.Stat(target); err == nil && info.Size() == int64(len(data)) {
		return target, true
	}

	tmp, err := os.CreateTemp(os.TempDir(), "copperlit-sound-*.wav")
	if err != nil {
		return "", false
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", false
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", false
	}
	if err := tmp.Close(); err != nil {
		return "", false
	}
	if err := os.Rename(tmpName, target); err != nil {
		return "", false
	}
	cleanup = false
	return target, true
}
