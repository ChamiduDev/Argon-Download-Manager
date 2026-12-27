package system

import (
	"testing"

	"flashget-go/internal/types"
)

func TestShouldNotifyGating(t *testing.T) {
	cfg := types.DefaultSettings()
	if !ShouldNotify(cfg, NotifyComplete) || !ShouldNotify(cfg, NotifyFailed) {
		t.Fatalf("expected defaults to allow complete and failed notifications")
	}

	// Master kill-switch suppresses all notifications even when per-event flags are true.
	cfg.NotificationsEnabled = false
	if ShouldNotify(cfg, NotifyComplete) || ShouldNotify(cfg, NotifyFailed) {
		t.Fatalf("expected master NotificationsEnabled=false to suppress all notifications")
	}

	cfg.NotificationsEnabled = true
	cfg.NotifyOnComplete = false
	if ShouldNotify(cfg, NotifyComplete) {
		t.Fatalf("expected NotifyOnComplete=false to suppress completion notification")
	}
	if !ShouldNotify(cfg, NotifyFailed) {
		t.Fatalf("expected NotifyFailed to remain enabled")
	}

	cfg.NotifyOnComplete = true
	cfg.NotifyOnFailed = false
	if ShouldNotify(cfg, NotifyFailed) {
		t.Fatalf("expected NotifyOnFailed=false to suppress failure notification")
	}
}
