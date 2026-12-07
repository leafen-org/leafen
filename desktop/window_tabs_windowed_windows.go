//go:build windows

package main

import (
	"reflect"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// keptPlace is where a frame is kept for the next start and whether it is
// maximized. One in full screen is kept where it was before it entered,
// maximized if it was then: Notion's app keeps a window's bounds outside
// full screen and brings it back so, never in full screen
// (7.44.1 getDesiredWindowDisplayState). Kept with no place, a window that
// ended in full screen came back at the first window's size.
func keptPlace(frame *application.WebviewWindow) (*[4]float64, bool) {
	if !frame.IsFullscreen() {
		return frameRect(frame), frameMaximized(frame)
	}
	placement, style, ok := placementBeforeFullScreen(frame)
	if !ok {
		return nil, false
	}
	rect := placement.RcNormalPosition
	if rect.Right <= rect.Left || rect.Bottom <= rect.Top {
		return nil, false
	}
	maximized := placement.ShowCmd == w32.SW_SHOWMAXIMIZED || style&w32.WS_MAXIMIZE != 0
	return &[4]float64{float64(rect.Left), float64(rect.Top), float64(rect.Right - rect.Left), float64(rect.Bottom - rect.Top)}, maximized
}

// placementBeforeFullScreen is the placement and style a window in full
// screen had as it entered, which Wails keeps to put back as it leaves
// (v3.1.0: impl.previousWindowPlacement, impl.previousWindowStyle,
// unexported) and offers no way to.
func placementBeforeFullScreen(frame *application.WebviewWindow) (w32.WINDOWPLACEMENT, uint32, bool) {
	impl := wailsWindowImpl(frame)
	if !impl.IsValid() {
		return w32.WINDOWPLACEMENT{}, 0, false
	}
	placement := impl.FieldByName("previousWindowPlacement")
	style := impl.FieldByName("previousWindowStyle")
	if !placement.IsValid() || !style.IsValid() || placement.Type() != reflect.TypeOf(w32.WINDOWPLACEMENT{}) || style.Kind() != reflect.Uint32 || !placement.CanAddr() || !style.CanAddr() {
		return w32.WINDOWPLACEMENT{}, 0, false
	}
	kept := *(*w32.WINDOWPLACEMENT)(unsafe.Pointer(placement.UnsafeAddr()))
	return kept, *(*uint32)(unsafe.Pointer(style.UnsafeAddr())), kept.Length != 0
}
