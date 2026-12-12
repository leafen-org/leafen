//go:build windows

package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// The system's notification settings on Windows, which its notifier doesn't
// answer for (it reports every app allowed): notifications turned off for
// all apps, or for this one, under Settings › System › Notifications.
const (
	windowsPushNotificationsKey = `Software\Microsoft\Windows\CurrentVersion\PushNotifications`
	windowsAppNotificationsKey  = `Software\Microsoft\Windows\CurrentVersion\Notifications\Settings\`
)

// systemShowsAppNotices says whether Windows shows this app's
// notifications: not when the person turned them off for every app or for
// Leafen (the name its notifications go by, main.go). A setting not written
// is on.
func systemShowsAppNotices() bool {
	return registryOn(windowsPushNotificationsKey, "ToastEnabled") && registryOn(windowsAppNotificationsKey+desktopAppName, "Enabled")
}

// noticesAllowedAfterNo: Windows asks no one, and its notifier's ask always
// answers yes, so a no stands as it came.
func noticesAllowedAfterNo() bool { return false }

// registryOn reads a switch of the person's: on unless it is there and 0.
func registryOn(path, name string) bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(name)
	if errors.Is(err, registry.ErrNotExist) || err != nil {
		return true
	}
	return value != 0
}
