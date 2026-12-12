//go:build (darwin && !ios) || windows

package main

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The app window's page goes before the app ends, as a browser's closed tab
// does: the page is taken to a blank page, which gives it its going
// (pagehide, and beforeunload before it) — the moment the page writes down on
// the device what it has not sent yet (web/src/lib/pageLeaving.ts and what
// hears it), for the app's next start to send. Ended at once, the page heard
// nothing: on Windows its web view went with what it held, and on a Mac
// WebKit stopped what it was writing in IndexedDB. The window shows the
// app's start screen, which holds little; but a window still sending what
// it kept from before (web/src/lib/desktopHandoff.ts) shows the pages, and
// those may hold typing not yet written down.
//
// The page is told first that the app closes it, so nothing on it asks to
// stay (an upload under way, a setting not saved). A page that says so goes
// to the blank page itself, once what it wrote down as it went is written
// (web/src/lib/pageLeaving.ts).

// pageLeaveWait is the most the page is given to go as the app ends: a page
// busy for long (drawing tens of thousands of lines) writes down what it
// holds once it gets there, and goes as soon as that is written.
const pageLeaveWait = 20 * time.Second

// leavePageScript has the page hear that the app closes it, then go to a
// blank page: at once, unless the page says it goes there itself.
const leavePageScript = `if (window.dispatchEvent(new Event("leafen:app-closes-page", { cancelable: true }))) location.replace("about:blank");`

// leavingWindow is the app window whose page goes first (main.go).
var leavingWindow *application.WebviewWindow

// letPageGo has the window's page go, then calls gone on the main thread:
// once the blank page has loaded in its place, or after wait.
func letPageGo(window *application.WebviewWindow, wait time.Duration, gone func()) {
	var once sync.Once
	var stop func()
	pagesGoing(true)
	finish := func() {
		once.Do(func() {
			pagesGoing(false)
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

// pagesLeft says the window's page has gone, the app ending.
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
// window closed with the background off, an update): its window goes (at
// once, or on a Mac once its page has gone: hideWhileGoing), and it ends
// once the page has gone (letPageGo), or after pageLeaveWait, and what it
// wrote down is on the disk (storageSettle); asked again then, it ends.
// Ending with the computer (logging out, shutting down) it ends at once, as
// a page's going would hold the computer up.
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
	window := leavingWindow
	end := func() {
		go func() {
			time.Sleep(storageSettle)
			pagesLeft.mu.Lock()
			pagesLeft.gone = true
			pagesLeft.mu.Unlock()
			application.Get().Quit()
		}()
	}
	if window == nil {
		end()
		return false
	}
	if hideWhileGoing {
		window.Hide()
	}
	letPageGo(window, pageLeaveWait, func() {
		if !hideWhileGoing {
			window.Hide()
		}
		end()
	})
	return false
}

// keepWindowPage names the app window whose page goes first as the app ends.
func keepWindowPage(window *application.WebviewWindow) { leavingWindow = window }
