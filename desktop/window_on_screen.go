//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The app's window stays inside the work area of the screen it is on: no
// wider or taller than it, its top left inside it. Opened at its size in the
// middle of the screen, the window on a 1366×768 Windows laptop (a work area
// under 860 high) stood above the screen, its title bar and window buttons
// out of reach; a work area smaller than the least size (a 1280×800 screen
// at 200% is 640 by under 400) lowers that too.

// keepOnScreen fits the window to its screen once it is made: as Windows
// places it, before its page has come and it shows, or else as it first
// shows. Fitted before the window was made, Wails read its size as 0×0 and
// gave it its least size (a new install's first window opened at 640×480).
// It is fitted again each time it is brought back (showAppWindow).
func keepOnScreen(window *application.WebviewWindow) {
	var once sync.Once
	fit := func(*application.WindowEvent) { once.Do(func() { fitOnScreen(window) }) }
	window.OnWindowEvent(events.Common.WindowDidMove, fit)
	window.OnWindowEvent(events.Common.WindowShow, fit)
}

// fitOnScreen fits the window inside its screen's work area, unless it is
// maximised, full screen or minimised, which the system places.
func fitOnScreen(window *application.WebviewWindow) {
	screen, err := window.GetScreen()
	if err != nil || screen == nil || screen.WorkArea.Width <= 0 || screen.WorkArea.Height <= 0 ||
		window.IsMaximised() || window.IsFullscreen() || window.IsMinimised() {
		return
	}
	area := screen.WorkArea
	if area.Width < windowMinWidth || area.Height < windowMinHeight {
		window.SetMinSize(min(windowMinWidth, area.Width), min(windowMinHeight, area.Height))
	}
	width, height := window.Size()
	if width <= 0 || height <= 0 {
		return
	}
	if width > area.Width || height > area.Height {
		width, height = min(width, area.Width), min(height, area.Height)
		window.SetSize(width, height)
	}
	x, y := window.RelativePosition()
	if inX, inY := max(0, min(x, area.Width-width)), max(0, min(y, area.Height-height)); inX != x || inY != y {
		window.SetRelativePosition(inX, inY)
	}
}
