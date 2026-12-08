//go:build (darwin && !ios) || windows

package main

import (
	"cmp"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A new window asked for — ⌘⇧N or Ctrl+Shift+N, the app menu's, a page
// asked to open in one — opens beside the window in front, as Notion's app
// opens one (7.44.1 getDesiredWindowDisplayState, read 2026-12-06): 20
// points right of and below it, the same size, maximized or in full screen
// if it is (fullScreenOnShow). Opened where the app opens a window by
// itself, it lay exactly over the window in front, which seemed to have
// lost its tabs (the Windows VM at 150%,
// 2026-12-06, where Notion's opened 31 by 30 pixels off — its 20 points).
// Notion's runs on past the screen's edge; here a new window stays in the
// work area, its window buttons in reach (keepFrameOnScreen): one that would
// cross the edge starts again at the work area's top left, and where the
// window in front is there itself — a window as large as the work area, as
// the app opens one on a small screen — it keeps its 20 points and gives up
// the size that would cross the edge.

// cascadeStep is how far a new window opens from the one in front, in points.
const cascadeStep = 20

// A window asked for while the one asked for before it has yet to show
// (Ctrl+Shift+N twice, faster than a window comes) opens beside that one,
// as windows asked for one at a time each open beside the last: it waits
// till that one has its place and has shown, looking again every
// placeWait, placeWaitAtMost at most, so the windows show in the order
// asked for and the last one asked for is in front. Beside the window in
// front alone, the second lay over the first, or, with that one not open
// yet and so no window to open beside, opened the work area's size at its
// top left (the Windows VM, 2026-12-06).
const (
	placeWait       = 16 * time.Millisecond
	placeWaitAtMost = time.Minute
)

// placeBurst is how long after a new window takes its place the next one
// asked for still opens beside it, whatever the windows' focus says by then.
const placeBurst = 2 * time.Second

// cascadeSource is the window a new one asked for opens beside: the newest
// one asked for that has yet to show — being made too — else the newest to
// take its place a moment ago, else the app's window in front, if one of
// its windows is. Windows asked for one after another go on from the last
// whatever the focus says meanwhile: a window being made on Windows takes
// the focus a moment, hidden, before it shows; the system's word stays a
// moment on the window the last was asked from; and a shown window's focus
// can come late, after the next was asked for — each way the next lay over
// the last (the Windows VM).
//
// With none of its windows in front — the app behind another app's window
// and asked from its icon's menu in the menu bar or the tray, or its
// command search in front — a new window opens beside none, where the
// window last in front is (placeAtLastFront), as Notion's app opens one
// beside its focused window only and else at its last focused window's
// place and size (7.46.1 getDesiredWindowDisplayState:
// getFocusedBrowserWindow, Electron's focused window, none while another
// app is in front). Beside the window last in front whatever the focus, it
// opened 20 points off it.
func (t *windowTabs) cascadeSource() *tabFrame {
	var asked, placed, front *tabFrame
	for _, frame := range slices.Concat(t.frames, t.making) {
		switch {
		case frame.yetToShow():
			if asked == nil || frame.opened.After(asked.opened) {
				asked = frame
			}
		case frame.window != nil && windowOpen(frame.window):
			if !frame.atStart && time.Since(frame.placedAt) < placeBurst && (placed == nil || frame.placedAt.After(placed.placedAt)) {
				placed = frame
			}
			if frame.window.IsFocused() {
				front = frame
			}
		}
	}
	return cmp.Or(asked, placed, front)
}

// made takes a window out of those being made (openFrame).
func (t *windowTabs) made(frame *tabFrame) {
	t.making = slices.DeleteFunc(t.making, func(each *tabFrame) bool { return each == frame })
}

// yetToShow says a window was asked for and has not taken its place and
// shown yet (adopt); the windows the app opens as it starts take the places
// they were kept at.
func (frame *tabFrame) yetToShow() bool {
	return frame.show && frame.placedAt.IsZero() && !frame.atStart
}

// waitsBeside has a new window asked for beside one yet to show wait till
// that one has its place and has shown, and says whether it waits; beside a
// window closed meanwhile, it opens as one with no window in front does.
func (t *windowTabs) waitsBeside(frame *tabFrame) bool {
	from := frame.beside
	if from == nil {
		return false
	}
	if !containsFrame(t.frames, from) && !containsFrame(t.making, from) {
		frame.beside = nil
		return false
	}
	if !from.placedAt.IsZero() || time.Since(frame.opened) > placeWaitAtMost {
		return false
	}
	time.AfterFunc(placeWait, func() { onMain(func() { t.adopt(frame) }) })
	return true
}

// A new window asked for with no window of the app's in front — the last
// one closed, hidden in the background (closeAsked), or behind another
// app's (cascadeSource) — opens where the window last in front is or was,
// its size, and zoomed or maximized if that one is, as
// Notion's app opens one at its last focused window's place with no window
// focused (7.46.1 getDesiredWindowDisplayState: lastFocusedWindowDisplayState,
// the normal bounds and isMaximized of the window in front, kept as it moves
// and is sized). It opened at the first window's size in the middle of the
// screen.

// lastLeft is the place of the window last in front among those closed
// (leaveFrame), and its turn in front (tabFrame.focused).
var lastLeft struct {
	place   *savedFrame
	focused int64
}

// noteLeaving keeps a closing window's place if it came in front after
// every window closed before it.
func (t *windowTabs) noteLeaving(frame *tabFrame) {
	if frame.focused >= lastLeft.focused {
		lastLeft.place, lastLeft.focused = t.savedFrameOf(frame), frame.focused
	}
}

// placeAtLastFront gives kept the place of the window last in front, open,
// hidden or closed.
func (t *windowTabs) placeAtLastFront(kept *savedFrame) {
	place, focused := lastLeft.place, lastLeft.focused
	for _, frame := range t.frames {
		if frame.focused > focused {
			place, focused = t.savedFrameOf(frame), frame.focused
		}
	}
	if place != nil && place.Frame != nil {
		box := *place.Frame
		kept.Frame, kept.Maximized = &box, place.Maximized
	}
}

// cascadeFrame places a new window beside from, the window in front, and
// has it take that window's state as it shows (takeFrontState) once
// placed: a Mac window zoomed so unzooms to that place.
func cascadeFrame(window, from *application.WebviewWindow) {
	placeBeside(window, from)
	takeFrontState(window, from)
}

// placeBeside places a new window beside from.
func placeBeside(window, from *application.WebviewWindow) {
	screen, err := from.GetScreen()
	if err != nil || screen == nil || screen.WorkArea.Width <= 0 || screen.WorkArea.Height <= 0 ||
		window.IsMaximised() || window.IsFullscreen() {
		keepFrameOnScreen(window)
		return
	}
	area := screen.WorkArea
	fitMinSize(window, area)
	source := from.Bounds()
	place := application.Rect{X: source.X + cascadeStep, Y: source.Y + cascadeStep,
		Width: min(source.Width, area.Width), Height: min(source.Height, area.Height)}
	if place.X+place.Width > area.X+area.Width || place.Y+place.Height > area.Y+area.Height {
		place.X, place.Y = area.X, area.Y
		if abs(source.X-area.X) < cascadeStep && abs(source.Y-area.Y) < cascadeStep {
			place.X, place.Y = area.X+cascadeStep, area.Y+cascadeStep
			place.Width, place.Height = min(place.Width, area.Width-cascadeStep), min(place.Height, area.Height-cascadeStep)
		}
	}
	// Its size first: a Mac window keeps its bottom left as it is sized.
	window.SetSize(place.Width, place.Height)
	window.SetPosition(place.X, place.Y)
}

// takeFrontState has a new window enter, as it first shows, the full screen
// or the maximized state of from, the window it opens from: beside it
// (cascadeFrame), or where a tab dragged out of it was let go (adopt) —
// Notion's app copies the focused window's isFullScreen and isMaximized for
// every new window, one at the pointer a tab dragged out of its tab bar
// opens too, and enters them before the window shows (7.44.1 newWindow,
// read 2026-12-06). Out of that state it is where it was placed. A window
// maximized and then put in full screen is in full screen.
func takeFrontState(window, from *application.WebviewWindow) {
	switch {
	case from.IsFullscreen():
		fullScreenOnShow(window)
	case from.IsMaximised():
		maximizeFrameOnShow(window)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
