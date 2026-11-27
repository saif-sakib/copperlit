//go:build !windows

package tray

import "fyne.io/systray"

func (c *Controller) startPlatform() {
	start, _ := systray.RunWithExternalLoop(c.onReady, c.onExit)
	go start()
}
