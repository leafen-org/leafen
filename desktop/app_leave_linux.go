//go:build linux && !android

package main

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// onPageLoaded calls loaded each time a page the window went into has loaded
// in it (app_leave.go) until the call it returns. WebKit says a navigation
// the app stopped — one opened in the browser instead (web_view_linux.c) —
// is over as it says a page has loaded, so a page counts once one has been
// gone into since the wait began (appWindowPages).
func onPageLoaded(window *application.WebviewWindow, loaded func()) func() {
	entered := appWindowPages.entered.Load()
	return window.OnWindowEvent(events.Linux.WindowLoadFinished, func(*application.WindowEvent) {
		if window != links.appWindow() || appWindowPages.entered.Load() != entered {
			loaded()
		}
	})
}

// computerEnding says whether the computer shuts down or starts again now, as
// logind has it; a computer without logind says it isn't.
func computerEnding() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	system, err := dbus.SystemBus()
	if err != nil {
		return false
	}
	var ending dbus.Variant
	manager := system.Object("org.freedesktop.login1", "/org/freedesktop/login1")
	if manager.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.freedesktop.login1.Manager", "PreparingForShutdown").Store(&ending) != nil {
		return false
	}
	shutting, _ := ending.Value().(bool)
	return shutting
}

// pagesGoing: a Linux desktop doesn't put an app with hidden windows to sleep.
func pagesGoing(bool) {}

// hideWhileGoing: the window goes at once as the app ends; its page goes on
// writing down what it holds all the same.
const hideWhileGoing = true

// storageSettle is the moment WebKit is given to put on the disk what the
// page wrote as it went: its storage is kept by a process of its own, which
// ends with the app.
const storageSettle = 500 * time.Millisecond
