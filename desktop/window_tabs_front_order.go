//go:build (darwin && !ios) || windows

package main

import (
	"sync/atomic"
	"time"
)

// The windows come back in the order they were last in front, the one the
// person left in front in front again, as Notion's app brings its windows
// back (7.46.1: each window's focus order kept as it is focused, written to
// its history with the rest of the window's state; rehydrateEntireAppInForeground
// opens them by that order, each focused as it opens, the last focused last).
//
// The order is kept as a window comes in front, as its place is
// (watchFrameEvents), so an app ended without quitting has it too, and once
// the app is asked to end it is held: ending, the app hides its windows,
// and each hidden brought the next forward, so the one in front at the end
// was kept second or last. And the windows the app opens as it starts show
// from the back one forward, each in front as it shows: each showed as its
// strip came, in no set order. With three windows, the one left in front
// came back behind another (the Windows VM, 2 starts of 2).

// frontHeld: the app is asked to end, and the windows' order is the one the
// person left them in (holdFrontOrder).
var frontHeld atomic.Bool

// holdFrontOrder keeps the windows' order as it is now, the app asked to
// end (pagesLeaveFirst).
func holdFrontOrder() { frontHeld.Store(true) }

// cameInFront takes a frame having come in front, as the window in front
// now, kept so in a moment; it says false once the order is held.
func (t *windowTabs) cameInFront(frame *tabFrame) bool {
	if frontHeld.Load() {
		return false
	}
	t.focus++
	frame.focused = t.focus
	t.keep()
	return true
}

// frameFocusCame takes a window's focus as Wails tells it: the window in
// front, unless it no longer is as its turn comes. Wails hands each
// window's focus to the app on a goroutine of its own, so two windows'
// focus can reach the app's thread the other way round: the windows the app
// opens as it starts show from the back one forward, each in front as it
// shows, and the focus of one shown before the one in front, come late, was
// kept as the window in front, unlike the screen, and the next start brought
// it in front (the Windows VM, 2026-12-08: 3 of 9 starts the app made of
// itself as it ended from the tray). A window the app brings in front is
// taken as it does so (focusFrame).
func (t *windowTabs) frameFocusCame(frame *tabFrame) {
	if frame.window.IsFocused() {
		t.frameFocused(frame)
	}
}

// startOrder are the windows opened at the start that have yet to show, the
// back one first.
var startOrder []*tabFrame

// waitStartOrder sets the order the windows opened at the start show in,
// given them front first.
func waitStartOrder(frames []*tabFrame) {
	startOrder = make([]*tabFrame, 0, len(frames))
	for i := len(frames) - 1; i >= 0; i-- {
		startOrder = append(startOrder, frames[i])
	}
}

// inStartOrder says a window opened at the start waits its turn to show.
func inStartOrder(frame *tabFrame) bool {
	for _, each := range startOrder {
		if each == frame {
			return true
		}
	}
	return false
}

// showAdopted shows a frame whose strip has just come into place (adopt):
// one the app opened as it started in its turn (showAtStart), one that
// shows itself at once and in front — but not one already open. A window
// opened at the start was shown in its turn while its own page's web view
// was still being made: Windows makes one on the window's thread, which
// meanwhile runs the app's other work — the other windows' strips coming
// and the start order showing them all, this one first — and once its web
// view was made, this window was shown and brought in front again, over the
// one left in front (the Windows VM, 2026-12-08: 5 starts of 10, the windows
// whose pages came last in front, a second or two after the start order).
func (t *windowTabs) showAdopted(frame *tabFrame) {
	switch {
	case frame.atStart && inStartOrder(frame):
		t.showAtStart()
	case frame.show && !(frame.atStart && openedAtLogin()) && !windowOpen(frame.window):
		frame.window.Show()
		t.focusFrame(frame)
	}
}

// showAtStart shows the windows opened at the start that are in place, from
// the back one forward, as far as the next has its strip in place: each
// shows and comes in front, as adopt shows a window, unless the app started
// behind its windows (opened at login) or the window waits for the app to
// show it (firstWindow). One shown meanwhile as it was asked for, or
// closed, is passed over, and so is one whose strip has not come
// placeWaitAtMost after it was opened, which shows itself once it is in
// place: a window's web view that doesn't start by then ends the app
// (webview_start_windows.go). A slow start makes the strips come late —
// on the Windows VM started again as it ended, its six web views came
// one by one over 9 s, and a wait of 5 s let the windows show out of
// order.
func (t *windowTabs) showAtStart() {
	for len(startOrder) > 0 {
		frame := startOrder[0]
		if containsFrame(t.frames, frame) && frame.atStart {
			if !frame.adopted {
				if wait := placeWaitAtMost - time.Since(frame.opened); wait > 0 {
					time.AfterFunc(wait, func() { onMain(t.showAtStart) })
					return
				}
			} else if frame.show && !openedAtLogin() && !windowOpen(frame.window) {
				frame.window.Show()
				t.focusFrame(frame)
			}
		}
		startOrder = startOrder[1:]
	}
}
