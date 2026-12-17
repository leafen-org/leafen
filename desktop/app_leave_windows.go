//go:build windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// onPageLoaded calls loaded each time a page the window went into has loaded
// in it (app_leave.go) until the call it returns. WebView2 tells of a
// navigation the app stopped before the window went into it — one opened in
// the browser instead (new_window_windows.go navigationStarting), as a frame
// sending the page away or a page opened as a full page — as completed too:
// counted, such a navigation as the app ended ended its wait at once, and
// the app with it, while the page was still writing down what it held. So a
// page counts once one has started loading in the app's window since the
// wait began (contentLoading), as a blank page or the page loaded again
// does. Until the app follows the window's page so, it stops none of its
// navigations, and each one counts.
func onPageLoaded(window *application.WebviewWindow, loaded func()) func() {
	entered := appWindowPages.entered.Load()
	return window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		if window != links.appWindow() || !appWindowPages.followed.Load() || appWindowPages.entered.Load() != entered {
			loaded()
		}
	})
}

// computerEnding: Windows ends the app with the computer by its own message,
// not by asking it to end.
func computerEnding() bool { return false }

// pagesGoing: Windows doesn't put an app with hidden windows to sleep.
func pagesGoing(bool) {}

// hideWhileGoing: a Windows app's window goes at once as it ends; its page
// goes on writing down what it holds all the same.
const hideWhileGoing = true

// storageSettle: WebView2 keeps what a page wrote as its process ends.
const storageSettle time.Duration = 0
