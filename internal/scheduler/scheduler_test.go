package scheduler

import (
	"testing"
	"time"
)

func TestInTimeWindow(t *testing.T) {
	at := func(h, m int) time.Time {
		return time.Date(2026, 12, 17, h, m, 0, 0, time.Local)
	}

	// Day window: 07:00 - 22:00
	if !InTimeWindow(at(7, 0), "07:00", "22:00") {
		t.Fatalf("expected 07:00 to be inside [07:00, 22:00)")
	}
	if !InTimeWindow(at(14, 30), "07:00", "22:00") {
		t.Fatalf("expected 14:30 to be inside [07:00, 22:00)")
	}
	if InTimeWindow(at(22, 0), "07:00", "22:00") {
		t.Fatalf("expected 22:00 to be outside [07:00, 22:00)")
	}
	if InTimeWindow(at(3, 0), "07:00", "22:00") {
		t.Fatalf("expected 03:00 to be outside [07:00, 22:00)")
	}

	// Night window crossing midnight: 22:00 - 07:00
	if !InTimeWindow(at(22, 0), "22:00", "07:00") {
		t.Fatalf("expected 22:00 to be inside [22:00, 07:00)")
	}
	if !InTimeWindow(at(2, 15), "22:00", "07:00") {
		t.Fatalf("expected 02:15 to be inside [22:00, 07:00)")
	}
	if InTimeWindow(at(7, 0), "22:00", "07:00") {
		t.Fatalf("expected 07:00 to be outside [22:00, 07:00)")
	}
	if InTimeWindow(at(15, 0), "22:00", "07:00") {
		t.Fatalf("expected 15:00 to be outside [22:00, 07:00)")
	}
}
