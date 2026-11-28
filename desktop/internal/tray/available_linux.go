//go:build linux || freebsd || openbsd || netbsd

package tray

import (
	"fmt"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

func HostAvailable(conn *dbus.Conn) bool {
	obj := conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	host, err := obj.GetProperty("org.kde.StatusNotifierWatcher.IsStatusNotifierHostRegistered")
	if err != nil {
		return false
	}
	ok, _ := host.Value().(bool)
	return ok
}

func trayRegistered(c *Controller) bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	names := conn.Names()
	if len(names) == 0 {
		return false
	}
	unique := names[0]
	if !HostAvailable(conn) {
		return false
	}
	obj := conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	v, err := obj.GetProperty("org.kde.StatusNotifierWatcher.RegisteredStatusNotifierItems")
	if err != nil {
		return false
	}
	items, _ := v.Value().([]string)
	pidName := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	for _, it := range items {
		if strings.HasPrefix(it, unique+"/") || it == unique || strings.HasPrefix(it, pidName) {
			return true
		}
	}
	return false
}
