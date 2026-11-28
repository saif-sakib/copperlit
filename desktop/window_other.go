//go:build !linux

package main

import "errors"

func runPlatformDesktop(windowProcess bool) error {
	if windowProcess {
		return errors.New("unsupported desktop window mode")
	}
	return runDesktopInProcess(nil)
}
