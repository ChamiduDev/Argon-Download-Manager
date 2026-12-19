//go:build !windows

package system

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const linuxDesktopName = "argon-download-manager.desktop"

func linuxDesktopPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "applications", linuxDesktopName), nil
}

// RegisterMagnetHandler registers Argon Download Manager as the x-scheme-handler/magnet handler on Linux.
func RegisterMagnetHandler() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	desktopPath, err := linuxDesktopPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(desktopPath), 0o755); err != nil {
		return err
	}
	entry := fmt.Sprintf(`[Desktop Entry]
Name=Argon Download Manager
Comment=Fast multi-segment HTTP and BitTorrent download manager
Exec=%q %%u
Icon=argon-download-manager
Terminal=false
Type=Application
Categories=Network;FileTransfer;
MimeType=x-scheme-handler/magnet;application/x-bittorrent;
`, exePath)
	if err := os.WriteFile(desktopPath, []byte(entry), 0o644); err != nil {
		return err
	}
	if _, err := exec.LookPath("xdg-mime"); err == nil {
		return exec.Command("xdg-mime", "default", linuxDesktopName, "x-scheme-handler/magnet").Run()
	}
	return nil
}

// UnregisterMagnetHandler removes the user-level magnet .desktop association on Linux.
func UnregisterMagnetHandler() error {
	if runtime.GOOS != "linux" {
		return nil
	}
	desktopPath, err := linuxDesktopPath()
	if err == nil {
		_ = os.Remove(desktopPath)
	}
	if _, err := exec.LookPath("update-desktop-database"); err == nil {
		_ = exec.Command("update-desktop-database", filepath.Dir(desktopPath)).Run()
	}
	return nil
}

// IsMagnetHandlerRegistered reports whether x-scheme-handler/magnet defaults to Argon on Linux.
func IsMagnetHandlerRegistered() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := exec.LookPath("xdg-mime"); err != nil {
		return false
	}
	out, err := exec.Command("xdg-mime", "query", "default", "x-scheme-handler/magnet").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == linuxDesktopName
}
