//go:build (darwin && !ios) || windows

package main

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A tab's page goes as a browser's closed tab does: before its web view is
// let go, the page is taken to a blank page, which gives it its going
// (pagehide, and beforeunload before it) — the moment the page writes down on
// the device what it has not sent yet (web/src/lib/pageLeaving.ts and what
// hears it), for a tab of the app still open to send at once and the app's
// next start otherwise. Let go at once, a closed tab's page heard nothing:
// on Windows its web view went with what it held (a 3,000-line undo, its
// window closed with Ctrl+Shift+W, never reached the server, nor stayed on
// the device; 2026-12-06), and on a Mac the page went on running hidden, its
// timers too, until WebKit let it go much later. The one way a tab's page
// ends (dropTabWindow) — a tab or window closed, a tab put away — and the app
// ending (pagesLeaveFirst) take it.
//
// The page is told first that the app closes it, so nothing on it asks to
// stay (an upload under way, a setting not saved): the app closed such a
// page without asking before, and a browser closing a tab asks no more once
// the tab is gone from its strip.

const (
	// pageLeaveWait is the most a closed tab's page is given to go: a page
	// busy for long (drawing tens of thousands of lines) writes down what it
	// holds once it gets there, its tab gone from the strip meanwhile.
	pageLeaveWait = 20 * time.Second
	// quitLeaveWait is the most the app waits, ending, for its tabs' pages to go.
	quitLeaveWait = 5 * time.Second
)

// leavePageScript has the page hear that the app closes it, then go to a blank page itself.
const leavePageScript = `window.dispatchEvent(new Event("leafen:app-closes-page")); location.replace("about:blank");`

// letPageGo has a tab's page go, then calls gone on the main thread: once
// the blank page has loaded in its place, or after wait.
func letPageGo(window *application.WebviewWindow, wait time.Duration, gone func()) {
	var once sync.Once
	var stop func()
	finish := func() {
		once.Do(func() {
			onMain(func() {
				if stop != nil {
					stop()
				}
				gone()
			})
		})
	}
	stop = window.OnWindowEvent(pageLoadedEvent, func(*application.WindowEvent) { finish() })
	time.AfterFunc(wait, finish)
	window.ExecJS(leavePageScript)
}

// pagesLeft says the app's tabs' pages have gone, the app ending.
var pagesLeft struct {
	mu    sync.Mutex
	gone  bool
	asked bool
}

// pagesLeaveFirst answers the app asked to end (⌘Q, the tray's Quit, the
// last window closed, an update): its windows go at once, and it ends once
// every tab's page has gone (letPageGo), or after quitLeaveWait; asked again
// then, it ends. Ending with the computer (logging out, shutting down) it
// ends at once, as a page's going would hold the computer up.
func pagesLeaveFirst() bool {
	pagesLeft.mu.Lock()
	defer pagesLeft.mu.Unlock()
	if pagesLeft.gone || computerEnding() {
		return true
	}
	if pagesLeft.asked {
		return false
	}
	pagesLeft.asked = true
	t := desktopTabs
	var windows []*application.WebviewWindow
	for _, frame := range t.frames {
		if frame.window != nil {
			frame.window.Hide()
		}
		for _, tab := range frame.section.tabs {
			if tab.window != nil {
				windows = append(windows, tab.window)
			}
		}
	}
	var left sync.WaitGroup
	for _, window := range windows {
		left.Add(1)
		letPageGo(window, quitLeaveWait, left.Done)
	}
	go func() {
		left.Wait()
		pagesLeft.mu.Lock()
		pagesLeft.gone = true
		pagesLeft.mu.Unlock()
		application.Get().Quit()
	}()
	return false
}
