//go:build !linux && !windows

package remote

func detectFirewall(_ int) (bool, string, string, string) {
	return false, "", "", ""
}
