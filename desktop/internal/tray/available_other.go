//go:build !(linux || freebsd || openbsd || netbsd)

package tray

func trayRegistered(c *Controller) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ready
}
