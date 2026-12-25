//go:build windows

package system

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modOle32  = windows.NewLazySystemDLL("ole32.dll")
	modUser32 = windows.NewLazySystemDLL("user32.dll")

	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")

	procFindWindowW              = modUser32.NewProc("FindWindowW")
	procEnumWindows              = modUser32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = modUser32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = modUser32.NewProc("IsWindowVisible")
	procIsWindow                 = modUser32.NewProc("IsWindow")
	procGetWindowTextLengthW     = modUser32.NewProc("GetWindowTextLengthW")
)

const (
	coinitApartmentThreaded = 0x2
	clsctxInprocServer      = 0x1
)

var (
	clsidTaskbarList = windows.GUID{
		Data1: 0x56FDF344,
		Data2: 0xFD6D,
		Data3: 0x11d0,
		Data4: [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90},
	}
	iidITaskbarList3 = windows.GUID{
		Data1: 0xEA1AFB91,
		Data2: 0x9E28,
		Data3: 0x4B86,
		Data4: [8]byte{0x90, 0xE9, 0x9E, 0x9F, 0x8A, 0x5E, 0xEF, 0xAF},
	}
)

type iTaskbarList3Vtbl struct {
	QueryInterface       uintptr
	AddRef               uintptr
	Release              uintptr
	HrInit               uintptr
	AddTab               uintptr
	DeleteTab            uintptr
	ActivateTab          uintptr
	SetActiveAlt         uintptr
	MarkFullscreenWindow uintptr
	SetProgressValue     uintptr
	SetProgressState     uintptr
}

type iTaskbarList3 struct {
	vtbl *iTaskbarList3Vtbl
}

type taskbarCmd struct {
	hwnd     uintptr
	state    TaskbarState
	current  uint64
	total    uint64
	setState bool
	setValue bool
}

var (
	taskbarOnce sync.Once
	taskbarCh   chan taskbarCmd
	cachedHWND  uintptr
	hwndMu      sync.Mutex
)

func initTaskbarWorker() {
	taskbarOnce.Do(func() {
		taskbarCh = make(chan taskbarCmd, 16)
		go taskbarWorkerLoop(taskbarCh)
	})
}

func taskbarWorkerLoop(ch <-chan taskbarCmd) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	// S_OK (0) or S_FALSE (1) both require CoUninitialize on this thread.
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}

	var tb *iTaskbarList3
	ensureTB := func() *iTaskbarList3 {
		if tb != nil {
			return tb
		}
		var ptr *iTaskbarList3
		r, _, _ := procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidTaskbarList)),
			0,
			clsctxInprocServer,
			uintptr(unsafe.Pointer(&iidITaskbarList3)),
			uintptr(unsafe.Pointer(&ptr)),
		)
		if r != 0 || ptr == nil {
			return nil
		}
		hrInit, _, _ := syscall.SyscallN(ptr.vtbl.HrInit, uintptr(unsafe.Pointer(ptr)))
		if hrInit != 0 {
			_, _, _ = syscall.SyscallN(ptr.vtbl.Release, uintptr(unsafe.Pointer(ptr)))
			return nil
		}
		tb = ptr
		return tb
	}

	defer func() {
		if tb != nil {
			_, _, _ = syscall.SyscallN(tb.vtbl.Release, uintptr(unsafe.Pointer(tb)))
			tb = nil
		}
	}()

	for cmd := range ch {
		obj := ensureTB()
		if obj == nil {
			continue
		}
		hwnd := cmd.hwnd
		if hwnd == 0 {
			hwnd = findMainWindowHWND()
		}
		if hwnd == 0 {
			continue
		}
		if cmd.setState {
			_, _, _ = syscall.SyscallN(obj.vtbl.SetProgressState, uintptr(unsafe.Pointer(obj)), hwnd, uintptr(cmd.state))
		}
		if cmd.setValue {
			_, _, _ = syscall.SyscallN(obj.vtbl.SetProgressValue, uintptr(unsafe.Pointer(obj)), hwnd, uintptr(cmd.current), uintptr(cmd.total))
		}
	}
}

func findMainWindowHWND() uintptr {
	hwndMu.Lock()
	if cachedHWND != 0 {
		valid, _, _ := procIsWindow.Call(cachedHWND)
		if valid != 0 {
			hwnd := cachedHWND
			hwndMu.Unlock()
			return hwnd
		}
		cachedHWND = 0
	}
	hwndMu.Unlock()

	curPID := windows.GetCurrentProcessId()

	// 1. Try exact window title match owned by the current process.
	if titlePtr, err := windows.UTF16PtrFromString("Argon Download Manager"); err == nil {
		hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(titlePtr)))
		if hwnd != 0 {
			var pid uint32
			_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
			if pid == curPID {
				hwndMu.Lock()
				cachedHWND = hwnd
				hwndMu.Unlock()
				return hwnd
			}
		}
	}

	// 2. Fallback: enumerate visible top-level windows with a title belonging to this PID.
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var pid uint32
		_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != curPID {
			return 1
		}
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		tLen, _, _ := procGetWindowTextLengthW.Call(hwnd)
		if tLen > 0 {
			found = hwnd
			return 0
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)

	if found != 0 {
		hwndMu.Lock()
		cachedHWND = found
		hwndMu.Unlock()
	}
	return found
}

func enqueueTaskbarCmd(cmd taskbarCmd) {
	initTaskbarWorker()
	select {
	case taskbarCh <- cmd:
	default:
		// Drop oldest stale update if channel is full so latest state wins.
		select {
		case <-taskbarCh:
		default:
		}
		select {
		case taskbarCh <- cmd:
		default:
		}
	}
}

// SetTaskbarProgress sets the numeric progress on the given window (or main window if hwnd == 0).
func SetTaskbarProgress(hwnd uintptr, current, total uint64) {
	enqueueTaskbarCmd(taskbarCmd{
		hwnd:     hwnd,
		current:  current,
		total:    total,
		setValue: true,
	})
}

// SetTaskbarState sets the Windows taskbar progress indicator state on the main window.
func SetTaskbarState(state TaskbarState) {
	enqueueTaskbarCmd(taskbarCmd{
		state:    state,
		setState: true,
	})
}

// ClearTaskbarProgress removes the taskbar progress indicator from the main window.
func ClearTaskbarProgress() {
	taskbarThrottleMu.Lock()
	lastTaskbarState = TaskbarNone
	lastTaskbarCurrent = 0
	lastTaskbarTotal = 0
	taskbarThrottleMu.Unlock()
	SetTaskbarState(TaskbarNone)
}

func applyTaskbarStateAndValue(state TaskbarState, current, total uint64) {
	cmd := taskbarCmd{
		state:    state,
		current:  current,
		total:    total,
		setState: true,
		setValue: state == TaskbarNormal || state == TaskbarPaused || state == TaskbarError,
	}
	enqueueTaskbarCmd(cmd)
}
