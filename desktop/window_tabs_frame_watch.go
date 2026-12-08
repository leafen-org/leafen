//go:build (darwin && !ios) || windows

package main

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// watchFrameEvents has a frame answer its own window's events. Its close
// button and ⌘⇧W close the window and its tabs, kept to open again; the
// last open one hides or ends the app (closeAsked). Taking the focus makes
// it the window in front (frameFocused).
//
// Moved or resized — by its title bar or edges, maximized, brought back
// from it, snapped, minimized — it is kept where it is now, as Notion's app
// keeps a window's place and whether it is maximized as it moves and
// resizes (7.46.1 ClassicWindowController handleMove and handleResize,
// written to its history within 30 s): ended without quitting, the app
// opens its windows where the person left them. Kept only as tabs changed
// and as the app quit, two windows moved and resized by hand came back
// after the app was ended at the places they had before, the maximized one
// not maximized, where Notion 7.44.1's window came back where it was moved,
// and maximized (the Windows VM, 2026-12-08). A window minimized is kept
// at its place and not maximized, as Notion keeps one minimized from
// maximized.
func (t *windowTabs) watchFrameEvents(frame *tabFrame) {
	frame.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if frame.closing.Load() || tabsQuitting.Load() {
			return
		}
		event.Cancel()
		onMain(func() { t.closeAsked(frame) })
	})
	frame.window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		onMain(func() { t.frameFocusCame(frame) })
	})
	for _, moved := range []events.WindowEventType{events.Common.WindowDidMove, events.Common.WindowDidResize} {
		frame.window.OnWindowEvent(moved, func(*application.WindowEvent) {
			if !frame.closing.Load() {
				t.keep()
			}
		})
	}
}

// keep writes the windows and tabs down a moment after they change, so an
// app that ends without quitting still opens them again. Once the app is
// ending it has kept them as they were (ending): a window closing with it
// writes nothing after.
var keepTimer struct {
	mu    sync.Mutex
	timer *time.Timer
}

func (t *windowTabs) keep() {
	if tabsQuitting.Load() {
		return
	}
	keepTimer.mu.Lock()
	defer keepTimer.mu.Unlock()
	if keepTimer.timer != nil {
		keepTimer.timer.Stop()
	}
	keepTimer.timer = time.AfterFunc(time.Second, func() { onMain(t.keepIfGoingOn) })
}

// keepIfGoingOn writes the windows down unless the app has begun to end,
// which keeps them itself (ending).
func (t *windowTabs) keepIfGoingOn() {
	if !tabsQuitting.Load() {
		t.keepNow()
	}
}
