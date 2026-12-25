package system

import (
	"testing"
	"time"

	"flashget-go/internal/types"
)

func resetTaskbarTestState() {
	taskbarThrottleMu.Lock()
	lastTaskbarEmit = time.Time{}
	lastTaskbarState = -1
	lastTaskbarCurrent = 0
	lastTaskbarTotal = 0
	taskbarErrorUntil = time.Time{}
	knownFailedIDs = make(map[string]struct{})
	taskbarThrottleMu.Unlock()
}

func TestAggregateTaskbarProgress(t *testing.T) {
	resetTaskbarTestState()
	now := time.Now()

	// 1. Empty / completed only -> None
	st, cur, tot := AggregateTaskbarProgress([]types.Download{
		{ID: "c1", Status: types.StatusCompleted, Downloaded: 100, Size: 100},
	}, now)
	if st != TaskbarNone || cur != 0 || tot != 0 {
		t.Fatalf("expected TaskbarNone, got (%v, %d, %d)", st, cur, tot)
	}

	// 2. Active downloads with known total size -> Normal aggregated
	st, cur, tot = AggregateTaskbarProgress([]types.Download{
		{ID: "a1", Status: types.StatusDownloading, Downloaded: 250, Size: 1000},
		{ID: "a2", Status: types.StatusReconnecting, Downloaded: 500, Size: 1000},
		{ID: "p1", Status: types.StatusPaused, Downloaded: 100, Size: 500},
	}, now)
	if st != TaskbarNormal || cur != 750 || tot != 2000 {
		t.Fatalf("expected TaskbarNormal (750/2000), got (%v, %d, %d)", st, cur, tot)
	}

	// 3. Active download with unknown size -> Indeterminate
	st, _, _ = AggregateTaskbarProgress([]types.Download{
		{ID: "u1", Status: types.StatusDownloading, Downloaded: 128, Size: 0},
	}, now)
	if st != TaskbarIndeterminate {
		t.Fatalf("expected TaskbarIndeterminate, got %v", st)
	}

	// 4. All active tasks paused -> Paused
	st, cur, tot = AggregateTaskbarProgress([]types.Download{
		{ID: "p1", Status: types.StatusPaused, Downloaded: 300, Size: 600},
	}, now)
	if st != TaskbarPaused || cur != 300 || tot != 600 {
		t.Fatalf("expected TaskbarPaused (300/600), got (%v, %d, %d)", st, cur, tot)
	}

	// 5. Newly failed download -> Error briefly, then clears after flash window
	st, _, _ = AggregateTaskbarProgress([]types.Download{
		{ID: "f1", Status: types.StatusFailed, Downloaded: 50, Size: 500},
	}, now)
	if st != TaskbarError {
		t.Fatalf("expected TaskbarError on new failure, got %v", st)
	}

	st, _, _ = AggregateTaskbarProgress([]types.Download{
		{ID: "f1", Status: types.StatusFailed, Downloaded: 50, Size: 500},
	}, now.Add(taskbarErrorFlashDur+time.Second))
	if st != TaskbarNone {
		t.Fatalf("expected TaskbarNone after error flash expires, got %v", st)
	}
}

func TestTaskbarHelpersSafe(t *testing.T) {
	resetTaskbarTestState()
	SetTaskbarState(TaskbarNormal)
	SetTaskbarProgress(0, 50, 100)
	UpdateTaskbarFromDownloads([]types.Download{
		{ID: "d1", Status: types.StatusDownloading, Downloaded: 50, Size: 100},
	})
	ClearTaskbarProgress()
}
