//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework CoreServices
#include <stdbool.h>
bool leafenQuitWithComputer(void);
void leafenPagesGoing(bool going);
*/
import "C"

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// onPageLoaded calls loaded each time the window's web view has loaded a
// page (app_leave.go) until the call it returns: WebKit tells of no
// navigation the app stopped before it began (new_window_darwin.m).
func onPageLoaded(window *application.WebviewWindow, loaded func()) func() {
	return window.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(*application.WindowEvent) { loaded() })
}

// computerEnding says the app is asked to end as the Mac logs out, restarts
// or shuts down, and so ends at once.
func computerEnding() bool { return bool(C.leafenQuitWithComputer()) }

// pagesGoing tells the Mac that the window's page is writing down what it
// holds as it goes (true as it starts, false once it has gone): meanwhile the
// app is kept from App Nap, which would slow it further behind a window
// another app covers.
func pagesGoing(going bool) { C.leafenPagesGoing(C.bool(going)) }

// hideWhileGoing: a Mac app's window stays as its page goes, ending, and
// goes once it has: hidden first, a page was slowed till it got nowhere in
// the app's wait, writing down 30,000 pasted lines (2026-12-07), as WebKit
// slows a page no window shows.
const hideWhileGoing = false

// storageSettle is how long the app, ending, waits once its page has gone:
// WebKit writes a page's localStorage to disk a moment after the page does,
// and ended at once the app lost what a page wrote down there as it
// went (2026-12-07: the list of 30,000 pasted lines' changes, gone with it).
const storageSettle = 1500 * time.Millisecond
