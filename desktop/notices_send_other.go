//go:build (darwin && !ios) || windows

package main

import "github.com/wailsapp/wails/v3/pkg/services/notifications"

// sendNotice shows a notice as the system's notification.
func sendNotice(notifier *notifications.NotificationService, notice notifications.NotificationOptions) error {
	return notifier.SendNotification(notice)
}
