//go:build !windows

package system

const defaultAccentHex = "#3b6cf6"

func GetAccentColor() (string, error) {
	return defaultAccentHex, nil
}
