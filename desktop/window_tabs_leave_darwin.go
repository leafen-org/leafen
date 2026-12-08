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

	"github.com/wailsapp/wails/v3/pkg/events"
)

// pageLoadedEvent is a tab's web view having loaded a page (window_tabs_leave.go).
var pageLoadedEvent = events.Mac.WebViewDidFinishNavigation

// computerEnding says the app is asked to end as the Mac logs out, restarts
// or shuts down, and so ends at once.
func computerEnding() bool { return bool(C.leafenQuitWithComputer()) }

// pagesGoing tells the Mac that tabs' pages are writing down what they hold
// as they go (true as one starts, false as it has gone): while any does, the
// app is kept from App Nap, which would slow them further behind a window
// another app covers.
func pagesGoing(going bool) { C.leafenPagesGoing(C.bool(going)) }

// hideWhileGoing: a Mac app's windows stay as their pages go, ending, and go
// once they have: hidden first, the pages were slowed till they got nowhere
// in the app's wait, writing down 30,000 pasted lines (2026-12-07), as
// WebKit slows a page no window shows.
const hideWhileGoing = false

// storageSettle is how long the app, ending, waits once its pages have gone:
// WebKit writes a page's localStorage to disk a moment after the page does,
// and ended at once the app lost what its pages wrote down there as they
// went (2026-12-07: the list of 30,000 pasted lines' changes, gone with it).
const storageSettle = 1500 * time.Millisecond
