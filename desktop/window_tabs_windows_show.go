//go:build windows

package main

import (
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// A new window that takes the state of the one it opens from — beside one
// maximized or in full screen, or a tab dragged out of one (takeFrontState)
// — and a window kept maximized brought back as the app starts
// (placeFrame) are in that state from the first frame they are drawn in, as
// Notion's app enters a new window's full screen or maximized state before
// it shows the window (7.44.1 newWindow). Entered once the window showed —
// full screen as Wails told of its show, a moment later, and maximized by a
// command posted to it — the window was first drawn plain where it was
// placed (the Windows VM at 100% and 125%, 2026-12-06). The frame's window
// procedure enters it as the window is about to show (WM_SHOWWINDOW, sent
// before it is visible), before any of it is drawn.

// aboutToShow is a frame about to show (WM_SHOWWINDOW): the first time kept
// off the screen till its strip has drawn (coverTillStripDrawn), and first
// in the state it is to enter (showFirst). It says whether it has shown
// already.
func aboutToShow(hwnd w32.HWND, chrome *frameChrome) bool {
	coverTillStripDrawn(hwnd)
	return chrome.onShow != showAsPlaced && showFirst(hwnd, chrome)
}

// stripDrawnAtMost is the longest a frame showing for the first time stays
// off the screen for its strip.
const stripDrawnAtMost = 800 * time.Millisecond

// coverTillStripDrawn keeps a frame showing for the first time cloaked —
// shown, its web views drawing, but not put on the screen — till its strip
// says it has drawn (stripDrawn), or a moment at most. Put on the screen as
// it showed, the window came up white for 100–800 ms as the app started in
// a dark theme, its web views not drawn yet (the Windows VM, 3 of 8 starts,
// 2026-12-06), and a new window's strip was empty for its first frames;
// cloaked, its strip drew in 230–540 ms as the app started and the window
// came up with it, in its theme's ground — as Notion's window shows its
// theme's ground from its first frame (Electron paints a window's
// backgroundColor so).
func coverTillStripDrawn(hwnd w32.HWND) {
	var frame *tabFrame
	for _, each := range desktopTabs.frames {
		if each.window != nil && hwndOf(each.window) == hwnd {
			frame = each
		}
	}
	if frame == nil || frame.stripDrawn || frame.coverUsed {
		return
	}
	frame.coverUsed = true
	on := int32(1)
	if w32.DwmSetWindowAttribute(hwnd, w32.DWMWA_CLOAK, unsafe.Pointer(&on), 4) != 0 {
		return
	}
	frame.covered = true
	time.AfterFunc(stripDrawnAtMost, func() { onMain(func() { uncoverFrame(frame) }) })
}

// uncoverFrame puts a frame kept off the screen on it, its own parts
// painted first.
func uncoverFrame(frame *tabFrame) {
	if !frame.covered {
		return
	}
	frame.covered = false
	hwnd := hwndOf(frame.window)
	if hwnd == 0 || !w32.IsWindow(hwnd) {
		return
	}
	w32.RedrawWindow(hwnd, nil, 0, w32.RDW_INVALIDATE|w32.RDW_ERASE|w32.RDW_ERASENOW|w32.RDW_UPDATENOW)
	off := int32(0)
	w32.DwmSetWindowAttribute(hwnd, w32.DWMWA_CLOAK, unsafe.Pointer(&off), 4)
}

// frameShow is the state a frame enters as it first shows.
type frameShow int

const (
	showAsPlaced frameShow = iota
	showMaximized
	showFullScreen
)

// enterOnShow has a frame enter a state as it first shows.
func enterOnShow(hwnd w32.HWND, state frameShow) {
	if chrome := frameChromes[hwnd]; chrome != nil {
		chrome.onShow = state
	}
}

// showFirst puts a frame about to show for the first time in the state it
// is to enter, and says whether it has shown it already. Maximized, it shows
// here so, in place of the plain show asked for, which then finds it shown.
// Full screen, it is restyled and sized to the screen it was placed on
// while still hidden (keepVisibility), and the show asked for shows it so;
// it leaves full screen for where it was placed (Wails keeps its placement
// as it enters).
func showFirst(hwnd w32.HWND, chrome *frameChrome) bool {
	state := chrome.onShow
	chrome.onShow = showAsPlaced
	switch state {
	case showMaximized:
		w32.ShowWindow(hwnd, w32.SW_SHOWMAXIMIZED)
		return true
	case showFullScreen:
		chrome.window.Fullscreen()
	}
	return false
}

// maximizeFrameOnShow has a new window maximized as it first shows, as
// the one in front it opens beside is (cascadeFrame).
func maximizeFrameOnShow(frame *application.WebviewWindow) {
	if hwnd := hwndOf(frame); hwnd != 0 {
		enterOnShow(hwnd, showMaximized)
	}
}

// fullScreenOnShow has a new window in full screen as it first shows, as the
// one it opens from is, its strip laid out for full screen from the start
// (no room kept for the window's buttons). A window opened from one full
// screen by F11 stayed a plain window, as Windows has no full screen of its
// own for a new window to enter.
func fullScreenOnShow(window *application.WebviewWindow) {
	hwnd := hwndOf(window)
	if hwnd == 0 || frameChromes[hwnd] == nil {
		return
	}
	enterOnShow(hwnd, showFullScreen)
	for _, frame := range desktopTabs.frames {
		if frame.window == window {
			frame.fullscreen = true
		}
	}
}

// styleChange is the STYLESTRUCT a WM_STYLECHANGING points to.
type styleChange struct {
	old, new uint32
}

// keepVisibility keeps a frame as visible or hidden as it is through a
// change of its style: showing and hiding it is ShowWindow's. Wails sets the
// visible style as it enters full screen, which showed a frame still hidden
// at once where it was placed, plain, for the 60–100 ms its entering took
// (the Windows VM, 2026-12-06), and puts back the style the frame had before
// as it leaves, which hid one that entered while hidden.
func keepVisibility(which uintptr, pointer unsafe.Pointer) {
	if int32(which) != w32.GWL_STYLE || pointer == nil {
		return
	}
	change := (*styleChange)(pointer)
	change.new = change.new&^w32.WS_VISIBLE | change.old&w32.WS_VISIBLE
}
