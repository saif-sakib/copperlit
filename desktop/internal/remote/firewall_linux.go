//go:build linux

package remote

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

func detectFirewall(port int) (active bool, name, hint, cmd string) {
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()

	if out, err := exec.CommandContext(ctx, "systemctl", "is-active", "ufw").Output(); err == nil &&
		strings.TrimSpace(string(out)) == "active" {
		return true, "UFW",
			fmt.Sprintf("UFW firewall is active and may block your phone on port %d. Allow it in a terminal:", port),
			fmt.Sprintf("sudo ufw allow %d/tcp", port)
	}

	if out, err := exec.CommandContext(ctx, "systemctl", "is-active", "firewalld").Output(); err == nil &&
		strings.TrimSpace(string(out)) == "active" {
		return true, "firewalld",
			fmt.Sprintf("firewalld is active and may block your phone on port %d. Allow it in a terminal:", port),
			fmt.Sprintf("sudo firewall-cmd --add-port=%d/tcp --permanent && sudo firewall-cmd --reload", port)
	}

	return false, "", "", ""
}
