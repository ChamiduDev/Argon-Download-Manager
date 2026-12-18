//go:build windows

package system

import (
	"sync"

	"github.com/energye/systray"
)

var (
	trayMu      sync.Mutex
	trayRunning bool
)

// StartTray initializes the Windows system tray icon and context menu.
// Returned stop function tears down the tray icon.
func StartTray(iconData []byte, onOpen, onExit func()) func() {
	trayMu.Lock()
	if trayRunning {
		trayMu.Unlock()
		return func() {}
	}
	trayRunning = true
	trayMu.Unlock()

	go systray.Run(func() {
		if len(iconData) > 0 {
			systray.SetIcon(iconData)
		}
		systray.SetTitle("Argon Download Manager")
		systray.SetTooltip("Argon Download Manager")

		systray.SetOnClick(func(menu systray.IMenu) {
			if onOpen != nil {
				onOpen()
			}
		})
		systray.SetOnDClick(func(menu systray.IMenu) {
			if onOpen != nil {
				onOpen()
			}
		})
		systray.SetOnRClick(func(menu systray.IMenu) {
			menu.ShowMenu()
		})

		mOpen := systray.AddMenuItem("Open Argon Download Manager", "Restore the main window")
		systray.AddSeparator()
		mExit := systray.AddMenuItem("Exit", "Completely exit Argon Download Manager")

		mOpen.Click(func() {
			if onOpen != nil {
				onOpen()
			}
		})
		mExit.Click(func() {
			if onExit != nil {
				onExit()
			}
		})
	}, func() {
		trayMu.Lock()
		trayRunning = false
		trayMu.Unlock()
	})

	return func() {
		trayMu.Lock()
		running := trayRunning
		trayMu.Unlock()
		if running {
			systray.Quit()
		}
	}
}
