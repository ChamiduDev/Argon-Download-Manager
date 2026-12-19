//go:build windows

package system

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// launchInstaller launches a Windows installer via ShellExecute so UAC elevation prompts cleanly.
func launchInstaller(exePath string) error {
	filePtr, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	dirPtr, _ := windows.UTF16PtrFromString(filepath.Dir(exePath))
	argsPtr, _ := windows.UTF16PtrFromString("/S /AUTOSTART")
	openPtr, _ := windows.UTF16PtrFromString("open")

	if err := windows.ShellExecute(0, openPtr, filePtr, argsPtr, dirPtr, windows.SW_SHOWNORMAL); err != nil {
		runasPtr, _ := windows.UTF16PtrFromString("runas")
		return windows.ShellExecute(0, runasPtr, filePtr, argsPtr, dirPtr, windows.SW_SHOWNORMAL)
	}
	return nil
}
