//go:build linux && !cgo

package pill

import "errors"

const platformSupported = false

// RunProcess is unavailable when built without CGO/GTK support.
func RunProcess() error {
	return errors.New("glass timer pill requires CGO and GTK3 support")
}
