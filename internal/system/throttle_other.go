//go:build !windows

package system

func DetectBusyEnvironment() (bool, string) {
	return false, ""
}
