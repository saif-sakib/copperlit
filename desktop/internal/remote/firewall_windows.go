//go:build windows

package remote

import "fmt"

func detectFirewall(port int) (active bool, name, hint, cmd string) {
	return true, "Windows Firewall",
		fmt.Sprintf("If your phone cannot load port %d over Wi-Fi, allow inbound TCP on Private networks (Administrator PowerShell):", port),
		fmt.Sprintf(`New-NetFirewallRule -DisplayName "Upsolve Tracker Remote" -Direction Inbound -LocalPort %d -Protocol TCP -Action Allow -Profile Private`, port)
}
