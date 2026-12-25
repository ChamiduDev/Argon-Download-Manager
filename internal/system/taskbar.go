package system

import (
	"sync"
	"time"

	"flashget-go/internal/types"
)

// TaskbarState represents Windows ITaskbarList3 TBPFLAG progress states.
type TaskbarState int

const (
	TaskbarNone          TaskbarState = 0x0 // TBPF_NOPROGRESS
	TaskbarIndeterminate TaskbarState = 0x1 // TBPF_INDETERMINATE
	TaskbarNormal        TaskbarState = 0x2 // TBPF_NORMAL
	TaskbarError         TaskbarState = 0x4 // TBPF_ERROR
	TaskbarPaused        TaskbarState = 0x8 // TBPF_PAUSED
)

const (
	taskbarThrottleInterval = 250 * time.Millisecond
	taskbarErrorFlashDur    = 4 * time.Second
)

var (
	taskbarThrottleMu   sync.Mutex
	lastTaskbarEmit     time.Time
	lastTaskbarState    TaskbarState = -1
	lastTaskbarCurrent  uint64
	lastTaskbarTotal    uint64
	taskbarErrorUntil   time.Time
	knownFailedIDs      = make(map[string]struct{})
)

// AggregateTaskbarProgress computes the aggregate taskbar state and byte progress
// from the current download list.
func AggregateTaskbarProgress(list []types.Download, now time.Time) (TaskbarState, uint64, uint64) {
	var (
		activeCount int
		activeDown  int64
		activeTotal int64
		activeKnown bool

		pausedCount int
		pausedDown  int64
		pausedTotal int64

		newlyFailed bool
	)

	currentFailed := make(map[string]struct{})
	for _, d := range list {
		switch d.Status {
		case types.StatusDownloading, types.StatusReconnecting:
			activeCount++
			if d.Downloaded > 0 {
				activeDown += d.Downloaded
			}
			if d.Size > 0 {
				activeKnown = true
				activeTotal += d.Size
			}
		case types.StatusPaused:
			pausedCount++
			if d.Downloaded > 0 {
				pausedDown += d.Downloaded
			}
			if d.Size > 0 {
				pausedTotal += d.Size
			}
		case types.StatusFailed, types.StatusExpired:
			currentFailed[d.ID] = struct{}{}
			if _, seen := knownFailedIDs[d.ID]; !seen {
				newlyFailed = true
			}
		}
	}

	taskbarThrottleMu.Lock()
	knownFailedIDs = currentFailed
	if newlyFailed {
		taskbarErrorUntil = now.Add(taskbarErrorFlashDur)
	}
	errActive := !taskbarErrorUntil.IsZero() && now.Before(taskbarErrorUntil)
	taskbarThrottleMu.Unlock()

	if activeCount > 0 {
		if activeKnown && activeTotal > 0 {
			cur := uint64(activeDown)
			tot := uint64(activeTotal)
			if cur > tot {
				cur = tot
			}
			return TaskbarNormal, cur, tot
		}
		return TaskbarIndeterminate, 0, 0
	}

	if errActive {
		return TaskbarError, 1, 1
	}

	if pausedCount > 0 {
		if pausedTotal > 0 {
			cur := uint64(pausedDown)
			tot := uint64(pausedTotal)
			if cur > tot {
				cur = tot
			}
			if cur == 0 {
				cur = 1
			}
			return TaskbarPaused, cur, tot
		}
		return TaskbarPaused, 1, 1
	}

	return TaskbarNone, 0, 0
}

// UpdateTaskbarFromDownloads aggregates download progress and applies a throttled
// update to the OS taskbar progress indicator.
func UpdateTaskbarFromDownloads(list []types.Download) {
	now := time.Now()
	state, cur, tot := AggregateTaskbarProgress(list, now)

	taskbarThrottleMu.Lock()
	stateChanged := state != lastTaskbarState
	if !stateChanged {
		if state == TaskbarNone || state == TaskbarIndeterminate {
			taskbarThrottleMu.Unlock()
			return
		}
		if cur == lastTaskbarCurrent && tot == lastTaskbarTotal {
			taskbarThrottleMu.Unlock()
			return
		}
		if now.Sub(lastTaskbarEmit) < taskbarThrottleInterval {
			taskbarThrottleMu.Unlock()
			return
		}
	}
	lastTaskbarEmit = now
	lastTaskbarState = state
	lastTaskbarCurrent = cur
	lastTaskbarTotal = tot
	taskbarThrottleMu.Unlock()

	applyTaskbarStateAndValue(state, cur, tot)
}
