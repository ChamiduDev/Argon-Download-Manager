//go:build windows

package system

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const defaultAccentHex = "#3b6cf6"

// GetAccentColor reads the Windows DWM accent color from the registry and returns #RRGGBB.
func GetAccentColor() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE)
	if err != nil {
		return defaultAccentHex, nil
	}
	defer k.Close()

	// AccentColor is stored as ABGR DWORD (0xAABBGGRR).
	if v, _, err := k.GetIntegerValue("AccentColor"); err == nil {
		r := byte(v & 0xFF)
		g := byte((v >> 8) & 0xFF)
		b := byte((v >> 16) & 0xFF)
		return fmt.Sprintf("#%02x%02x%02x", r, g, b), nil
	}

	// ColorizationColor is stored as ARGB DWORD (0xAARRGGBB).
	if v, _, err := k.GetIntegerValue("ColorizationColor"); err == nil {
		r := byte((v >> 16) & 0xFF)
		g := byte((v >> 8) & 0xFF)
		b := byte(v & 0xFF)
		return fmt.Sprintf("#%02x%02x%02x", r, g, b), nil
	}

	return defaultAccentHex, nil
}
