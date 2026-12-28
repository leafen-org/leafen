//go:build linux && !android

package main

import (
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// setTaskbarIcon gives the tray the leaf for the panel it stands in: light on
// GNOME's and Ubuntu's, which is dark in either theme, and elsewhere by the
// desktop's theme, as its panel is. While the person has unread notifications
// it carries a dot.
func setTaskbarIcon(desktop *application.App, tray *application.SystemTray) {
	give := func() {
		icon := trayLightTaskbar
		if darkPanelAlways() || desktop.Env.IsDarkMode() {
			icon = trayDarkTaskbar
		}
		if trayUnread.Load() {
			icon = withUnreadDot(icon)
		}
		tray.SetIcon(icon)
	}
	trayGive.Store(&give)
	give()
	desktop.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) { give() })
}

// darkPanelAlways says whether the desktop's panel is dark whichever its theme.
func darkPanelAlways() bool {
	for _, name := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(name, "GNOME") || strings.EqualFold(name, "Unity") {
			return true
		}
	}
	return false
}

// setMenuBarIcon is a Mac's (tray_darwin.go).
func setMenuBarIcon([]byte) bool { return false }

func iconServices() []application.Service { return nil }

// showIconUnread does nothing: the launcher's icon shows no count on a Linux
// desktop, and the tray's dot says there are unread notifications.
func (*DesktopNotices) showIconUnread(int) error { return nil }
