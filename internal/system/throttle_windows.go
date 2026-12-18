//go:build windows

package system

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procGetClassNameW       = user32.NewProc("GetClassNameW")
)

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winMonitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

var callProcessNames = map[string]string{
	"zoom.exe":     "Zoom call",
	"teams.exe":    "Microsoft Teams",
	"ms-teams.exe": "Microsoft Teams",
	"discord.exe":  "Discord",
	"skype.exe":    "Skype",
	"webex.exe":    "Webex",
	"obs64.exe":    "OBS Studio",
}

// DetectBusyEnvironment checks if a call/meeting app or an exclusive fullscreen window is active.
func DetectBusyEnvironment() (bool, string) {
	if reason := detectCallProcess(); reason != "" {
		return true, reason
	}
	if isFullscreenForeground() {
		return true, "Fullscreen app"
	}
	return false, ""
}

func detectCallProcess() string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err != nil {
		return ""
	}
	for {
		exeName := strings.ToLower(filepath.Base(windows.UTF16ToString(pe.ExeFile[:])))
		if label, ok := callProcessNames[exeName]; ok {
			return label
		}
		if err := windows.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	return ""
}

func isFullscreenForeground() bool {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return false
	}
	var clsBuf [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&clsBuf[0])), uintptr(len(clsBuf)))
	if n > 0 {
		cls := syscall.UTF16ToString(clsBuf[:n])
		if cls == "Progman" || cls == "WorkerW" || cls == "Shell_TrayWnd" {
			return false
		}
	}
	var wr winRect
	r1, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	if r1 == 0 {
		return false
	}
	const monitorDefaultToNearest = 2
	hmon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if hmon == 0 {
		return false
	}
	var mi winMonitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	r2, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi)))
	if r2 == 0 {
		return false
	}
	return wr.Left <= mi.RcMonitor.Left &&
		wr.Top <= mi.RcMonitor.Top &&
		wr.Right >= mi.RcMonitor.Right &&
		wr.Bottom >= mi.RcMonitor.Bottom
}
