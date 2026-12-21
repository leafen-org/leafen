//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/w32"

// What the app window's title bar does (service_window_windows_frame.go):
// its look as the person's screens are, and the window's own page kept under
// it.

// theme draws the bar light or dark, as the row of tabs beside it is, and
// the ground each web view is on till its page draws.
func (bar *titleBar) theme(dark bool) {
	if bar.dark != dark {
		bar.dark = dark
		bar.redraw()
	}
	for _, view := range tabViews {
		view.paintGround()
	}
}

// redraw has the bar drawn again.
func (bar *titleBar) redraw() {
	if area := barRect(bar.hwnd); area != nil {
		w32.InvalidateRect(bar.hwnd, area, false)
	}
}

// How keepPageUnder places the page.
const (
	pageRoomOnly  = iota // the room above it alone, for Wails to place it
	pageNewView          // placed now as well if its WebView2 is new
	pageEveryView        // placed now as well, whatever the WebView2
)

// keepPageUnder keeps the window's page under the bar: Wails places its
// WebView2 at the room it leaves around it (its padding) each time the
// window changes size, its scale or its state, so the room above is the
// bar's — none in full screen. Placed after Wails instead, the page flashed
// over the bar at each step of a resize. The page is placed here as well
// where Wails won't till the next change: a WebView2 made anew, which comes
// over the whole window, and a change of scale. A controller is told to
// move only when it isn't there: each such call waits on its browser.
func (bar *titleBar) keepPageUnder(how int) {
	window := bar.window
	padding := chromiumPadding(window)
	if padding == nil {
		return
	}
	padding.Top = barHeight(bar.hwnd)
	holder, controller := wailsChromiumPart(window, "controller", "*edge.ICoreWebView2Controller")
	if how == pageRoomOnly || controller == nil || (how == pageNewView && holder == bar.placed) {
		return
	}
	client := clientRect(bar.hwnd)
	if client == nil || client.Right <= 0 || client.Bottom <= 0 {
		return
	}
	bar.placed = holder
	want := w32.RECT{Left: client.Left + padding.Left, Top: min(client.Top+padding.Top, client.Bottom),
		Right: client.Right - padding.Right, Bottom: client.Bottom - padding.Bottom}
	if viewBounds(controller) != want {
		putBounds(controller, want)
	}
}
