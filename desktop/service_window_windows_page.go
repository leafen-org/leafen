//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/w32"

// What the app window's title bar says and does (service_window_windows_frame.go):
// its words and look as the page tells them, a press of its buttons,
// and the page kept under it.

// say has the bar say what words do: a service's, or the plain bar's for nil.
func (bar *titleBar) say(words *ServiceBarWords) {
	if words != nil {
		copied := *words
		words = &copied
	}
	if (bar.words == nil) != (words == nil) || (words != nil && *words != *bar.words) {
		bar.words, bar.hover, bar.pressed = words, partNone, partNone
		bar.accessChanged()
		bar.redraw()
	}
}

// theme draws the bar light or dark over the page's ground.
func (bar *titleBar) theme(dark bool, ground rgb) {
	if bar.dark != dark || bar.ground != ground {
		bar.dark, bar.ground = dark, ground
		bar.redraw()
	}
}

// redraw has the bar drawn again.
func (bar *titleBar) redraw() {
	if area := barRect(bar.hwnd); area != nil {
		w32.InvalidateRect(bar.hwnd, area, false)
	}
}

// press does what the bar's button pressed asks: of the window's page, or
// the app's own on a visit to a service (service_window.go pressBar).
func (bar *titleBar) press(part int) {
	commitComposing(bar.hwnd)
	button := map[int]int{partServices: barToServices, partOnWeb: barOpenOnWeb}[part]
	go pressBar(button)
}

// commitComposing ends the text the page is still composing as it stands:
// the keys go to the window and back, as Wails hands them back to the page
// a window takes them as (its WM_SETFOCUS), and the input method lets go of
// what it composed as its field loses them. Only while the page has them.
func commitComposing(hwnd w32.HWND) {
	focus := w32.GetFocus()
	if focus == 0 || focus == hwnd || w32.GetForegroundWindow() != hwnd {
		return
	}
	w32.SetFocus(hwnd)
	if w32.GetFocus() == hwnd {
		if bar := titleBars[hwnd]; bar != nil && bar.window != nil {
			if controller := controllerOf(bar.window); controller != nil {
				controller.call(controllerMoveFocus, 0)
			}
		}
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
