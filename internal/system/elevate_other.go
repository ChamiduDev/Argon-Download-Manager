//go:build !windows

package system

import "os/exec"

func launchInstaller(exePath, _ string) error {
	return exec.Command(exePath).Start()
}

func readInstallDirFromRegistry() string {
	return ""
}
