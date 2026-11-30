//go:build linux

package pill

import (
	"encoding/json"
	"os"
	"os/exec"
	"sync"
	"time"
)

type linuxDriver struct {
	mu      sync.Mutex
	active  bool
	updates chan State
	stopCh  chan struct{}
	doneCh  chan struct{}
}

func newPlatformDriver() driver {
	return &linuxDriver{}
}

func (d *linuxDriver) Show(st State) error {
	if !platformSupported {
		return nil
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}

	d.Hide()

	r, w, err := os.Pipe()
	if err != nil {
		return err
	}

	// Start from the same executable so tray core and pill stay version-matched.
	cmd := exec.Command("/proc/self/exe", "--timer-pill")
	cmd.Args[0] = "copperlit"
	cmd.ExtraFiles = []*os.File{r}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		_ = r.Close()
		_ = w.Close()
		return err
	}
	_ = r.Close()

	updates := make(chan State, 1)
	updates <- st
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})

	d.mu.Lock()
	d.active = true
	d.updates = updates
	d.stopCh = stopCh
	d.doneCh = doneCh
	d.mu.Unlock()

	go d.writerLoop(cmd, w, updates, stopCh, doneCh)
	return nil
}

func (d *linuxDriver) writerLoop(cmd *exec.Cmd, w *os.File, updates chan State, stopCh, doneCh chan struct{}) {
	defer func() {
		d.mu.Lock()
		if d.stopCh == stopCh {
			d.active = false
			d.updates = nil
			d.stopCh = nil
			d.doneCh = nil
		}
		d.mu.Unlock()
		close(doneCh)
	}()

	enc := json.NewEncoder(w)
	waitExit := make(chan error, 1)
	go func() {
		waitExit <- cmd.Wait()
	}()

loop:
	for {
		select {
		case <-stopCh:
			break loop
		case err := <-waitExit:
			_ = err
			_ = w.Close()
			return
		case st := <-updates:
			if err := enc.Encode(st); err != nil {
				break loop
			}
		}
	}

	_ = w.Close()
	select {
	case <-waitExit:
	case <-time.After(2 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-waitExit
	}
}

func (d *linuxDriver) Update(st State) {
	d.mu.Lock()
	active := d.active
	updates := d.updates
	stopCh := d.stopCh
	d.mu.Unlock()

	if !active || updates == nil || stopCh == nil {
		return
	}
	select {
	case <-stopCh:
		return
	default:
	}
	// Replace any unread stale frame so only the latest state reaches the UI process.
	select {
	case updates <- st:
	default:
		select {
		case <-updates:
		default:
		}
		select {
		case updates <- st:
		default:
		}
	}
}

func (d *linuxDriver) Hide() {
	d.mu.Lock()
	if !d.active {
		d.mu.Unlock()
		return
	}
	stopCh := d.stopCh
	d.active = false
	d.updates = nil
	d.stopCh = nil
	d.doneCh = nil
	d.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
}

func (d *linuxDriver) Stop() {
	d.mu.Lock()
	if !d.active {
		d.mu.Unlock()
		return
	}
	stopCh := d.stopCh
	doneCh := d.doneCh
	d.active = false
	d.updates = nil
	d.stopCh = nil
	d.doneCh = nil
	d.mu.Unlock()

	if stopCh != nil {
		close(stopCh)
	}
	if doneCh != nil {
		select {
		case <-doneCh:
		case <-time.After(2 * time.Second):
		}
	}
}
