package system

import "flashget-go/internal/types"

type NotifyKind string

const (
	NotifyComplete NotifyKind = "complete"
	NotifyFailed   NotifyKind = "failed"
)

type NotificationRequest struct {
	Kind           NotifyKind
	DownloadID     string
	Title          string
	Message        string
	ActionLabel    string
	ActionID       string
	IncludeActions bool
	OnAction       func(actionID string)
}

// ShouldNotify evaluates notification settings and enforces NotificationsEnabled as the master switch.
func ShouldNotify(cfg types.Settings, kind NotifyKind) bool {
	if !cfg.NotificationsEnabled {
		return false
	}
	switch kind {
	case NotifyComplete:
		return cfg.NotifyOnComplete
	case NotifyFailed:
		return cfg.NotifyOnFailed
	default:
		return true
	}
}
