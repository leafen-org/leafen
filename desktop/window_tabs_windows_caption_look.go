//go:build windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// captionLook is what a frame's buttons are drawn in (paintCaption): the
// bar under them and its line, their symbols, and the color a hover and a
// press lay over the bar, with how strongly.
type captionLook struct {
	bar, border, symbol, base rgb
	hovered, pressed          int
}

// captionLookOf is a frame's buttons' look as the pages' colors and the
// shade its shown page lays over the strip have it now.
func captionLookOf(hwnd w32.HWND) captionLook {
	look := desktopTabs.look
	// Under the buttons is the tab bar's end: the page's color with its line.
	page := cssColor(look.Colors["page"], rgb{0xff, 0xff, 0xff})
	drawn := captionLook{symbol: cssColor(look.Colors["icon"], rgb{0x91, 0x91, 0x8e}), hovered: 0x22, pressed: 0x42}
	if look.Dark {
		page = cssColor(look.Colors["page"], rgb{0x19, 0x19, 0x19})
		drawn.base, drawn.hovered, drawn.pressed = rgb{0xff, 0xff, 0xff}, 0x1a, 0x33
	}
	border := cssColorOn(look.Colors["line"], page, page.over(rgb{0x2a, 0x1c, 0x00}, 0x12))
	bar := page
	if !look.Dark {
		bar, border = page.over(rgb{0xff, 0xff, 0xff}, 0x1a), border.over(rgb{0xff, 0xff, 0xff}, 0x1a)
	}
	drawn.bar, drawn.border = shadedCaption(hwnd, bar, border)
	return drawn
}

// paintFrameChrome draws the frame's buttons again as their look changes —
// the pages' colors, the shade over the strip. The strip is drawn again at
// each change its page tells (drawStrip); drawn again with it each time,
// the buttons were painted 15–19 times for the sidebar folded and opened
// ten times, 80–330 ms of the app's thread in all, one up to 136 ms (the
// Windows VM, 2026-12-07). A hover, a press, the window maximized and the
// line's fade draw them again themselves.
func paintFrameChrome(window *application.WebviewWindow) {
	hwnd := hwndOf(window)
	if chrome := frameChromes[hwnd]; hwnd != 0 && chrome != nil && chrome.painted != captionLookOf(hwnd) {
		w32.InvalidateRect(hwnd, captionRect(hwnd), false)
	}
}
