//go:build !windows

package system

import "os/exec"

func launchInstaller(exePath string) error {
	return exec.Command(exePath).Start()
}
