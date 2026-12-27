package scheduler

import (
	"testing"
	"time"

	"flashget-go/internal/types"
)

func TestMatchBandwidthRule(t *testing.T) {
	// Monday 2026-12-21 14:30
	monAfternoon := time.Date(2026, 12, 21, 14, 30, 0, 0, time.Local)
	// Sunday 2026-12-20 23:30
	sunNight := time.Date(2026, 12, 20, 23, 30, 0, 0, time.Local)

	rules := []types.BandwidthRule{
		{
			ID:        "r-disabled",
			Enabled:   false,
			StartTime: "00:00",
			EndTime:   "23:59",
			CapBps:    1024,
			Priority:  99,
		},
		{
			ID:        "r-workday",
			Enabled:   true,
			Days:      []int{int(time.Monday), int(time.Tuesday)},
			StartTime: "09:00",
			EndTime:   "17:00",
			CapBps:    512 * 1024,
			Priority:  5,
		},
		{
			ID:        "r-highprio",
			Enabled:   true,
			Days:      []int{int(time.Monday)},
			StartTime: "14:00",
			EndTime:   "15:00",
			CapBps:    128 * 1024,
			Priority:  10,
		},
		{
			ID:        "r-overnight",
			Enabled:   true,
			StartTime: "22:00",
			EndTime:   "06:00",
			CapBps:    0,
			Priority:  3,
		},
	}

	got, ok := MatchBandwidthRule(rules, monAfternoon)
	if !ok || got.ID != "r-highprio" {
		t.Fatalf("expected r-highprio on Monday 14:30, got ok=%v rule=%+v", ok, got)
	}

	gotNight, ok := MatchBandwidthRule(rules, sunNight)
	if !ok || gotNight.ID != "r-overnight" {
		t.Fatalf("expected r-overnight on Sunday 23:30, got ok=%v rule=%+v", ok, gotNight)
	}

	// Monday 18:00 matches none of the enabled rules
	monEvening := time.Date(2026, 12, 21, 18, 0, 0, 0, time.Local)
	if r, ok := MatchBandwidthRule(rules, monEvening); ok {
		t.Fatalf("expected no rule match at Monday 18:00, got %+v", r)
	}
}
