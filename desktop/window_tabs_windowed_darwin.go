//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include <stdbool.h>

void leafenTabsWatchWindowed(void *frame);
bool leafenTabsWindowedFrame(void *frame, double *x, double *y, double *width, double *height);
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// watchWindowed has a frame keep its place as it enters full screen
// (window_tabs_windowed_darwin.m).
func watchWindowed(native unsafe.Pointer) {
	C.leafenTabsWatchWindowed(native)
}

// keptPlace is where a frame is kept for the next start. One in full screen
// is kept where it was before it entered: Notion's app keeps a window's
// bounds outside full screen and brings it back so, never in full screen
// (7.44.1 getDesiredWindowDisplayState). Kept with no place, a window that
// ended in full screen came back at the first window's size. A Mac
// window's zoom isn't kept (frameMaximized).
func keptPlace(frame *application.WebviewWindow) (*[4]float64, bool) {
	if rect := frameRect(frame); rect != nil {
		return rect, false
	}
	native := frame.NativeWindow()
	if native == nil {
		return nil, false
	}
	var x, y, width, height C.double
	if !bool(C.leafenTabsWindowedFrame(native, &x, &y, &width, &height)) {
		return nil, false
	}
	return &[4]float64{float64(x), float64(y), float64(width), float64(height)}, false
}
