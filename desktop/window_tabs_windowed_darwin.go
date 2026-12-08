//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include <stdbool.h>

void leafenTabsWatchWindowed(void *frame);
bool leafenTabsKeptFrame(void *frame, double *x, double *y, double *width, double *height, bool *zoomed);
void leafenTabsZoomPlaced(void *frame);
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// watchWindowed has a frame keep its own place as it enters full screen
// and as it moves or is sized unzoomed (window_tabs_windowed_darwin.m).
func watchWindowed(native unsafe.Pointer) {
	C.leafenTabsWatchWindowed(native)
}

// keptPlace is where a frame is kept for the next start, and whether it is
// zoomed: a zoomed one at the frame it had before, as Notion's app keeps a
// window's normal bounds and whether it is maximized apart, a Mac window's
// zoom too, and brings it back at those bounds, zoomed again (7.46.1
// getDesiredWindowDisplayState and its window's maximize as it shows) — kept
// at its zoomed frame, a window zoomed as the app ended came back that size
// unzoomed, 1900×1030, and stayed so when unzoomed. One in full screen is
// kept where it was before it entered: Notion's app keeps a window's bounds
// outside full screen and brings it back so, never in full screen
// (7.44.1 getDesiredWindowDisplayState). Kept with no place, a window that
// ended in full screen came back at the first window's size.
func keptPlace(frame *application.WebviewWindow) (*[4]float64, bool) {
	native := frame.NativeWindow()
	if native == nil {
		return nil, false
	}
	var x, y, width, height C.double
	var zoomed C.bool
	if !bool(C.leafenTabsKeptFrame(native, &x, &y, &width, &height, &zoomed)) {
		return nil, false
	}
	return &[4]float64{float64(x), float64(y), float64(width), float64(height)}, bool(zoomed)
}

// zoomPlaced zooms a frame placed at its kept frame, as it was kept
// (placeFrame).
func zoomPlaced(native unsafe.Pointer) {
	C.leafenTabsZoomPlaced(native)
}
