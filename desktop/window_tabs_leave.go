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
// the tab is gone from its strip. A page that says so goes to the blank page
// itself, once what it wrote down as it went is written
// (web/src/lib/pageLeaving.ts): taken there at once, a Mac tab's page lost
// what it was writing in IndexedDB then, which WebKit stops with the page
// (2026-12-07: 30,000 lines pasted and the tab closed at once, 7,000 lines
// and every line's words were on neither the server nor the device).

// pageLeaveWait is the most a closed tab's page is given to go, the app
// ending too: a page busy for long (drawing tens of thousands of lines)
// writes down what it holds once it gets there, its tab or the app's windows
// gone meanwhile, and goes as soon as that is written. Ending, the app gave
// its pages 5 s before, less than a page just given 30,000 lines may take
// to get to its going and write them down (2026-12-07).
const pageLeaveWait = 20 * time.Second

// leavePageScript has the page hear that the app closes it, then go to a
// blank page: at once, unless the page says it goes there itself.
const leavePageScript = `if (window.dispatchEvent(new Event("leafen:app-closes-page", { cancelable: true }))) location.replace("about:blank");`

// reloadPageScript has the page hear that the app reloads it: it writes
// down what it holds as a closing page does, then loads again itself.
const reloadPageScript = `if (window.dispatchEvent(new CustomEvent("leafen:app-closes-page", { cancelable: true, detail: "reload" }))) location.reload();`

// letPageGo has a tab's page go, then calls gone on the main thread: once
// the blank page has loaded in its place, or after wait.
func letPageGo(window *application.WebviewWindow, wait time.Duration, gone func()) {
	afterPageLoads(window, wait, leavePageScript, func(bool) { gone() })
}

// reloadPage reloads a tab's page (보기 › 다시 불러오기) as it goes when its tab
// closes: reloaded at once, a Mac tab's page lost what it was writing down in
// IndexedDB as it went (2026-12-07: 30,000 lines pasted and reloaded at once,
// 8,000 lines and every line's words were gone). A page that doesn't load
// again by pageLeaveWait (too busy, or stuck) is reloaded by the app.
func reloadPage(window *application.WebviewWindow) {
	afterPageLoads(window, pageLeaveWait, reloadPageScript, func(loaded bool) {
		if !loaded {
			window.Reload()
		}
	})
}

// afterPageLoads runs script in a tab's page, then calls then on the main
// thread once a page has loaded in it (true), or after wait (false).
func afterPageLoads(window *application.WebviewWindow, wait time.Duration, script string, then func(loaded bool)) {
	var once sync.Once
	var stop func()
	pagesGoing(true)
	finish := func(loaded bool) {
		once.Do(func() {
			pagesGoing(false)
			onMain(func() {
				if stop != nil {
					stop()
				}
				then(loaded)
			})
		})
	}
	stop = window.OnWindowEvent(pageLoadedEvent, func(*application.WindowEvent) { finish(true) })
	time.AfterFunc(wait, func() { finish(false) })
	window.ExecJS(script)
}

// pagesLeft says the app's tabs' pages have gone, the app ending.
var pagesLeft struct {
	mu    sync.Mutex
	gone  bool
	asked bool
}

// appEnding says the app was asked to end (pagesLeaveFirst): it ends.
func appEnding() bool {
	pagesLeft.mu.Lock()
	defer pagesLeft.mu.Unlock()
	return pagesLeft.asked
}

// pagesLeaveFirst answers the app asked to end (⌘Q, the tray's Quit, the
// last window closed, an update): its windows go (at once, or on a Mac once
// their pages have gone: hideWhileGoing), and it ends once every tab's page
// has gone (letPageGo), or after pageLeaveWait, and what they wrote down is
// on the disk (storageSettle); asked again then, it ends. Ending with the
// computer (logging out, shutting down) it ends at once, as a page's going
// would hold the computer up.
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
	noteEnding()
	holdFrontOrder()
	t := desktopTabs
	var windows []*application.WebviewWindow
	var frames []*application.WebviewWindow
	for _, frame := range t.frames {
		if frame.window != nil {
			frames = append(frames, frame.window)
		}
		for _, tab := range frame.section.tabs {
			if tab.window != nil {
				windows = append(windows, tab.window)
			}
		}
	}
	hide := func() {
		for _, frame := range frames {
			frame.Hide()
		}
	}
	if hideWhileGoing {
		hide()
	}
	var left sync.WaitGroup
	for _, window := range windows {
		left.Add(1)
		letPageGo(window, pageLeaveWait, left.Done)
	}
	go func() {
		left.Wait()
		if !hideWhileGoing {
			onMain(hide)
		}
		time.Sleep(storageSettle)
		pagesLeft.mu.Lock()
		pagesLeft.gone = true
		pagesLeft.mu.Unlock()
		application.Get().Quit()
	}()
	return false
}
