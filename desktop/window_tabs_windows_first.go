//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/w32"

// A tab's page's WebView2 draws, till its first document has loaded, a blank
// of its own in the system's theme — #121212 on a Windows in dark mode,
// whatever ground the app gives it — so a window started in the light theme
// showed its page's room dark for 0.5–0.9 s before the page came (the
// Windows VM, 2026-12-06; in the dark theme #121212 before the page's own
// #191919). Till then it stands beside the frame's room, outside what shows
// of the frame and still in view, so its page starts as one in view does
// (hidden, it waits till shown — keepBehind): the frame's own ground, the
// page's last (lastWindowBackground), shows there meanwhile, as Notion's
// window shows its theme's ground before its page.

// tabViewsLoaded says, by a tab window's ID, that its WebView2 has loaded
// its first document (keepTabWindowHidden).
var tabViewsLoaded = map[uint]bool{}

// tabViewPlace is where a tab's WebView2 goes in its frame: under the strip
// (tabViewRect), or just beside the frame's room, the same size, till its
// first document has loaded.
func tabViewPlace(frame w32.HWND, tab *appTab) w32.RECT {
	rect := tabViewRect(frame)
	if tab.window != nil && !tabViewsLoaded[tab.window.ID()] {
		width := rect.Right - rect.Left
		rect.Left, rect.Right = rect.Left+width, rect.Right+width
	}
	return rect
}
