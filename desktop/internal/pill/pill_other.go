//go:build !linux && !windows

package pill

const platformSupported = false

type noopDriver struct{}

func newPlatformDriver() driver { return noopDriver{} }
func (noopDriver) Show(State) error { return nil }
func (noopDriver) Update(State)     {}
func (noopDriver) Hide()            {}
func (noopDriver) Stop()            {}

// RunProcess is a no-op outside Linux.
func RunProcess() error {
	return nil
}
