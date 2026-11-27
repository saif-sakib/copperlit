//go:build windows

package tray

import (
	"runtime"

	"fyne.io/systray"
)

func (c *Controller) startPlatform() {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(c.onReady, c.onExit)
	}()
}
