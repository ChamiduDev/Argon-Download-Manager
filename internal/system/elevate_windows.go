//go:build windows

package system

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// launchInstaller launches a Windows installer via ShellExecute so UAC elevation prompts cleanly.
// When installDir is provided, it passes NSIS /D=<dir> (unquoted, last arg) to preserve custom locations.
func launchInstaller(exePath, installDir string) error {
	filePtr, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return err
	}
	dirPtr, _ := windows.UTF16PtrFromString(filepath.Dir(exePath))
	args := "/S /AUTOSTART"
	if cleanDir := filepath.Clean(strings.TrimSpace(installDir)); cleanDir != "" && cleanDir != "." {
		args += " /D=" + cleanDir
	}
	argsPtr, _ := windows.UTF16PtrFromString(args)
	openPtr, _ := windows.UTF16PtrFromString("open")

	if err := windows.ShellExecute(0, openPtr, filePtr, argsPtr, dirPtr, windows.SW_SHOWNORMAL); err != nil {
		runasPtr, _ := windows.UTF16PtrFromString("runas")
		return windows.ShellExecute(0, runasPtr, filePtr, argsPtr, dirPtr, windows.SW_SHOWNORMAL)
	}
	return nil
}

func readInstallDirFromRegistry() string {
	subkeys := []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\ArgonArgon Download Manager`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Argon Download Manager`,
	}
	roots := []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER}
	for _, root := range roots {
		for _, sub := range subkeys {
			k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			loc, _, err := k.GetStringValue("InstallLocation")
			if err != nil || strings.TrimSpace(loc) == "" {
				if uninst, _, uErr := k.GetStringValue("UninstallString"); uErr == nil && uninst != "" {
					uninst = strings.Trim(strings.TrimSpace(uninst), `"`)
					loc = filepath.Dir(uninst)
				}
			}
			_ = k.Close()
			if clean := filepath.Clean(strings.TrimSpace(loc)); clean != "" && clean != "." {
				return clean
			}
		}
	}
	return ""
}
