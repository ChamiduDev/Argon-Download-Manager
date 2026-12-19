//go:build windows

package system

import (
	"fmt"
	"sync"

	"github.com/energye/systray"
)

type TrayCallbacks struct {
	OnOpen      func()
	OnPauseAll  func()
	OnResumeAll func()
	OnExit      func()
}

var (
	trayMu       sync.Mutex
	trayRunning  bool
	trayStatusMI *systray.MenuItem
	lastTrayHUD  string
)

func formatTraySpeed(bps float64) string {
	if bps <= 0 {
		return "0 B/s"
	}
	const kb = 1024.0
	const mb = 1024.0 * 1024.0
	switch {
	case bps >= mb:
		return fmt.Sprintf("%.2f MB/s", bps/mb)
	case bps >= kb:
		return fmt.Sprintf("%.1f KB/s", bps/kb)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

// UpdateTrayHUD updates the tray tooltip and status menu item when the summary changes.
func UpdateTrayHUD(active int, downBps float64) {
	var statusTitle, tooltip string
	if active <= 0 {
		statusTitle = "Idle · 0 active"
		tooltip = "Argon Download Manager — Idle"
	} else {
		spd := formatTraySpeed(downBps)
		statusTitle = fmt.Sprintf("Active: %d · ↓ %s", active, spd)
		tooltip = fmt.Sprintf("Argon Download Manager — %d active (↓ %s)", active, spd)
	}

	trayMu.Lock()
	if !trayRunning || statusTitle == lastTrayHUD {
		trayMu.Unlock()
		return
	}
	lastTrayHUD = statusTitle
	mi := trayStatusMI
	trayMu.Unlock()

	systray.SetTooltip(tooltip)
	if mi != nil {
		mi.SetTitle(statusTitle)
	}
}

// StartTray initializes the Windows system tray icon and context menu.
// Returned stop function tears down the tray icon.
func StartTray(iconData []byte, cb TrayCallbacks) func() {
	trayMu.Lock()
	if trayRunning {
		trayMu.Unlock()
		return func() {}
	}
	trayRunning = true
	lastTrayHUD = ""
	trayMu.Unlock()

	go systray.Run(func() {
		if len(iconData) > 0 {
			systray.SetIcon(iconData)
		}
		systray.SetTitle("Argon Download Manager")
		systray.SetTooltip("Argon Download Manager — Idle")

		systray.SetOnClick(func(menu systray.IMenu) {
			if cb.OnOpen != nil {
				cb.OnOpen()
			}
		})
		systray.SetOnDClick(func(menu systray.IMenu) {
			if cb.OnOpen != nil {
				cb.OnOpen()
			}
		})
		systray.SetOnRClick(func(menu systray.IMenu) {
			menu.ShowMenu()
		})

		mStatus := systray.AddMenuItem("Idle · 0 active", "Current download status")
		mStatus.Disable()
		trayMu.Lock()
		trayStatusMI = mStatus
		trayMu.Unlock()

		systray.AddSeparator()
		mOpen := systray.AddMenuItem("Open Argon Download Manager", "Restore the main window")
		mPauseAll := systray.AddMenuItem("Pause All", "Pause all active downloads")
		mResumeAll := systray.AddMenuItem("Resume All", "Resume paused downloads")
		systray.AddSeparator()
		mExit := systray.AddMenuItem("Quit", "Completely exit Argon Download Manager")

		mOpen.Click(func() {
			if cb.OnOpen != nil {
				cb.OnOpen()
			}
		})
		mPauseAll.Click(func() {
			if cb.OnPauseAll != nil {
				cb.OnPauseAll()
			}
		})
		mResumeAll.Click(func() {
			if cb.OnResumeAll != nil {
				cb.OnResumeAll()
			}
		})
		mExit.Click(func() {
			if cb.OnExit != nil {
				cb.OnExit()
			}
		})
	}, func() {
		trayMu.Lock()
		trayRunning = false
		trayStatusMI = nil
		lastTrayHUD = ""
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
