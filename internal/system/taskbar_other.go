//go:build !windows

package system

// SetTaskbarProgress is a no-op on non-Windows platforms.
func SetTaskbarProgress(_ uintptr, _, _ uint64) {}

// SetTaskbarState is a no-op on non-Windows platforms.
func SetTaskbarState(_ TaskbarState) {}

// ClearTaskbarProgress is a no-op on non-Windows platforms.
func ClearTaskbarProgress() {}

func applyTaskbarStateAndValue(_ TaskbarState, _, _ uint64) {}
