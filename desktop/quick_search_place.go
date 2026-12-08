//go:build (darwin && !ios) || windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// The command search window comes up in the middle of the screen under the
// pointer, as Notion's (centerWindowOnDisplay, 7.44.1), at the size it is
// made, 755 × 700 — or taller, as the person made it. Notion's keeps that
// size on every screen (its source; not seen on a screen smaller than it).
// Kept so on a screen it did not fit, the window's top, where the search
// field is, went off the screen: on the Windows VM at 125% (1280 × 800, a
// work area 1024 × 592 for a window 755 × 700) 67 px of it, the field not
// to be seen, and 21 px at 150% (1920 × 1080). So the window is no bigger
// than the room the screen leaves it — what the taskbar, or the menu bar
// and the Dock, leave — and stays in that room; its page holds the search
// alone, at the window's size.

// screenBox is a box on the screen, in the screen's own units: pixels on
// Windows, points on a Mac (whose y goes up — the same in what follows).
type screenBox struct{ x, y, width, height int }

// quickSearchPlace is where a window width × height goes on a screen: in the
// middle of middle (the screen's whole, or its work area), no bigger than
// the work area, and moved into it where the middle left it partly out.
func quickSearchPlace(middle, work screenBox, width, height int) screenBox {
	width, height = min(width, work.width), min(height, work.height)
	x := max(work.x, min(middle.x+(middle.width-width)/2, work.x+work.width-width))
	y := max(work.y, min(middle.y+(middle.height-height)/2, work.y+work.height-height))
	return screenBox{x, y, width, height}
}

// placeOnPointerScreen puts the window on the screen under the pointer
// (quickSearchPlace). Its least size, 755 × 700 as made, comes down to the
// room that screen leaves, and goes back up on a screen with room for it.
func placeOnPointerScreen(window *application.WebviewWindow) {
	screen, ok := pointerScreen(window)
	if !ok {
		return
	}
	// Scaled as Wails sizes the window it makes, rounding down.
	width := int(float64(quickSearchWidth) * screen.scale)
	height := max(int(float64(quickSearchHeight)*screen.scale), screen.height)
	place := quickSearchPlace(screen.middle, screen.work, width, height)
	least := func(length, made int) int {
		if length >= int(float64(made)*screen.scale) {
			return made
		}
		return int(float64(length) / screen.scale)
	}
	window.SetMinSize(least(place.width, quickSearchWidth), least(place.height, quickSearchHeight))
	placeWindow(window, place)
}

// screenUnderPointer is the screen under the pointer as placeOnPointerScreen
// reads it: its middle and work area, its units per CSS pixel, and the
// window's height now in those units (0 when it tells nothing).
type screenUnderPointer struct {
	middle, work screenBox
	scale        float64
	height       int
}
