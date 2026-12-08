package main

import "github.com/wailsapp/wails/v3/pkg/application"

// A window with no place of its own to open at — the first one the app
// ever opens, one asked for with no window to open beside nor one in front
// before it (placeAtLastFront) — opens at this size in the middle of the
// screen's work area, as Notion's app opens one
// (7.46.1 getDesiredWindowDisplayState with no stored state: 1320×860, its
// place left to the system, which centres it), or as large as the work area
// where that is smaller, its top left inside it (keepFrameOnScreen, before
// it shows), as the system fits Notion's.
const windowWidth, windowHeight = 1320, 860

// The window shrinks no further than this, as Notion's app's (640×480, the
// least size it gives its windows on the Mac and Windows alike): the strip,
// the sidebar and the page all stay. Without one a Mac window went down to
// 87×33, its three lights alone (seen 2026-12-06), and hard to take hold of
// again at a screen's edge.
const windowMinWidth, windowMinHeight = 640, 480

// fitMinSize lowers a window's least size to a work area smaller than it, so
// the window still fits the screen it opens on, as its size does: a
// 1280×800 screen at 200% is 640 by under 400.
func fitMinSize(window *application.WebviewWindow, area application.Rect) {
	if area.Width < windowMinWidth || area.Height < windowMinHeight {
		window.SetMinSize(min(windowMinWidth, area.Width), min(windowMinHeight, area.Height))
	}
}

// keepFrameOnScreen keeps a window of the app's tabs inside the work area of
// the screen it opens on: no wider or taller than it, its top left inside
// it — the first window, a new window with no window in front to open
// beside (cascadeFrame keeps its own in the work area too) and one brought
// back alike. Opened at the app's size and centred, a new window on a
// 1280×800 Windows screen stood 34 px above the screen at 100% and its tab
// strip and window buttons with it, out of reach (seen 2026-12-06). It is
// fitted once made, as its strip comes (adopt): fitted as the app's services
// started, before the window was made, Wails read its size as 0×0 and gave
// it its least size, and the first window of a new install opened at
// 640×480 on a 1280×800 Windows screen (the Windows VM, 2026-12-08). A
// window opened where a tab was let go stays there, as Notion's does.
func keepFrameOnScreen(window *application.WebviewWindow) {
	screen, err := window.GetScreen()
	if err != nil || screen == nil || screen.WorkArea.Width <= 0 || screen.WorkArea.Height <= 0 ||
		window.IsMaximised() || window.IsFullscreen() {
		return
	}
	area := screen.WorkArea
	fitMinSize(window, area)
	width, height := window.Size()
	if width > area.Width || height > area.Height {
		width, height = min(width, area.Width), min(height, area.Height)
		window.SetSize(width, height)
	}
	x, y := window.RelativePosition()
	if inX, inY := max(0, min(x, area.Width-width)), max(0, min(y, area.Height-height)); inX != x || inY != y {
		window.SetRelativePosition(inX, inY)
	}
}

// appWindowOptions are an app window's, opening on the page at path: the
// first window's, and each one a page asks to open in a new window
// (new_window.go).
func appWindowOptions(path string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:            "Leafen",
		Width:            windowWidth,
		Height:           windowHeight,
		MinWidth:         windowMinWidth,
		MinHeight:        windowMinHeight,
		URL:              path,
		BackgroundColour: lastWindowBackground(),
		// A video's own full-screen control, as in a browser: WebKit leaves it out
		// unless the page may go full screen (seen 2026-11-05: the player had none).
		Mac: application.MacWindow{
			WebviewPreferences: application.MacWebviewPreferences{
				FullscreenEnabled: application.Enabled,
				// Tab goes to every button, box and link, as in Chrome, and ⌥Tab
				// to text fields alone: WebKit's own default, under the system's
				// keyboard navigation turned off, gives Tab to text fields only
				// (seen 2026-11-15: a screen of buttons took no Tab at all).
				TabFocusesLinks:             application.Enabled,
				ApplicationNameForUserAgent: safariUserAgentName(),
				// A video site's player starts after its press has passed, which a
				// WebKit view holding media for a gesture refuses: YouTube stayed on
				// its picture (seen 2026-11-05). A browser lets a page play once used.
				EnableAutoplayWithoutUserAction: application.Enabled,
			},
		},
	}
}
