//go:build !windows

package system

func StartTray(iconData []byte, onOpen, onExit func()) func() {
	return func() {}
}
