//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework CoreServices
#include <stdbool.h>
bool leafenQuitWithComputer(void);
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/events"

// pageLoadedEvent is a tab's web view having loaded a page (window_tabs_leave.go).
var pageLoadedEvent = events.Mac.WebViewDidFinishNavigation

// computerEnding says the app is asked to end as the Mac logs out, restarts
// or shuts down, and so ends at once.
func computerEnding() bool { return bool(C.leafenQuitWithComputer()) }
