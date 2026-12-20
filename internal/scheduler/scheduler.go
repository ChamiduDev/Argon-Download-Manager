package scheduler

import (
	"context"
	"strconv"
	"strings"
	"time"

	"flashget-go/internal/types"
)

func parseMinutes(hhmm string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// InTimeWindow reports whether now falls inside [startHHMM, endHHMM), handling windows that cross midnight.
func InTimeWindow(now time.Time, startHHMM, endHHMM string) bool {
	start, ok1 := parseMinutes(startHHMM)
	end, ok2 := parseMinutes(endHHMM)
	if !ok1 || !ok2 {
		return true
	}
	if start == end {
		return true
	}
	cur := now.Hour()*60 + now.Minute()
	if start < end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}

type Callbacks struct {
	GetSettings  func() types.Settings
	OnStartAll   func()
	OnStopAll    func()
	HasScheduled func() bool
	OnTick       func(nowMs int64)
}

func Run(ctx context.Context, cb Callbacks) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	idleTicks := 0

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if cb.HasScheduled != nil && !cb.HasScheduled() {
				idleTicks++
				if idleTicks%5 != 0 {
					continue
				}
			} else {
				idleTicks = 0
			}
			if cb.OnTick != nil {
				cb.OnTick(now.UnixMilli())
			}
		}
	}
}
