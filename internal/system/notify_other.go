//go:build !windows

package system

import "context"

// SendNativeNotification is a safe no-op on non-Windows platforms;
// callers fall back to in-app UI toast notifications with action buttons.
func SendNativeNotification(_ context.Context, _ NotificationRequest) bool {
	return false
}
