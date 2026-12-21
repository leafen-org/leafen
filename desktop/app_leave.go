//go:build (darwin && !ios) || windows || (linux && !android)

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
// WebKit stopped what it was writing in IndexedDB. The window shows the pages
// (service_window.go), which may hold typing not yet written down.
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

// reloadPageScript has the page hear that the app loads it again: it writes
// down what it holds as a page going does, then loads again itself.
const reloadPageScript = `if (window.dispatchEvent(new CustomEvent("leafen:app-closes-page", { cancelable: true, detail: "reload" }))) location.reload();`

// leavingWindow is the app window whose page goes first (main.go).
var leavingWindow *application.WebviewWindow

// leavingServer is the app's own server, which ends once the page has gone
// (background_desktop.go).
var leavingServer *localServer

// letPageGo has the window's page go, then calls gone on the main thread:
// once the blank page has loaded in its place, or after wait.
func letPageGo(window *application.WebviewWindow, wait time.Duration, gone func()) {
	afterPageLoads(window, wait, leavePageScript, func(bool) { gone() })
}

// reloadPage loads the window's page again (보기 › 다시 불러오기) as it goes when
// the app ends: loaded again at once, a Mac's page lost what it was writing
// down in IndexedDB as it went. A page that doesn't load again by
// pageLeaveWait (too busy, or stuck) is loaded by the app.
func reloadPage(window *application.WebviewWindow) {
	if id, _ := tabs.shownOwn(); id != "" {
		onMain(func() { tabViewRun(window, id, reloadPageScript) })
		return
	}
	afterPageLoads(window, pageLeaveWait, reloadPageScript, func(loaded bool) {
		if !loaded {
			window.Reload()
		}
	})
}

// afterPageLoads runs script in the window's page, then calls then on the
// main thread once a page the window went into has loaded in it (true), or
// after wait (false): a navigation the app stopped — and opened in the
// browser instead — leaves the page where it was, going on with what it
// writes down (onPageLoaded).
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
	stop = onPageLoaded(window, func() { finish(true) })
	time.AfterFunc(wait, func() { finish(false) })
	window.ExecJS(script)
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

// pageGone says the window's page has gone, the app ending: its window may
// close now (background_desktop.go).
func pageGone() bool {
	pagesLeft.mu.Lock()
	defer pagesLeft.mu.Unlock()
	return pagesLeft.gone
}

// pagesLeaveFirst answers the app asked to end (⌘Q, the tray's Quit, the
// window closed with the background off, an update): its window goes (at
// once, or on a Mac once its page has gone: hideWhileGoing), and it ends
// once the page has gone (letPageGo), or after pageLeaveWait, and what it
// wrote down is on the disk (storageSettle); asked again then, it ends.
// Ending with the computer (logging out, shutting down) it ends at once, as
// a page's going would hold the computer up. Else a tab that would lose
// something is asked about first (window_tabs_end.go).
func pagesLeaveFirst() bool {
	pagesLeft.mu.Lock()
	defer pagesLeft.mu.Unlock()
	// The servers the menu bar asks hear that the app is away while its page
	// goes, and the app ends once they have (notices_computer_desktop.go).
	if pagesLeft.gone || computerEnding() {
		go menuBarComputer.ends(computerEndTellWait)
		return true
	}
	if pagesLeft.asked || !tabsAskedToEnd() {
		return false
	}
	pagesLeft.asked = true
	noteEnding()
	go menuBarComputer.ends(computerEndTellWait)
	window := leavingWindow
	end := func() {
		go func() {
			time.Sleep(storageSettle)
			menuBarComputer.ends(computerEndTellWait)
			// The app's own server ends here rather than on the main thread
			// as the app's last step (main.go OnShutdown): it takes most of a
			// second, and a Mac app asked to open meanwhile — its Dock icon,
			// `open` — hears that on the main thread alone, so the request
			// was lost with the app and no window came (startAgainOnceEnded).
			if leavingServer != nil {
				leavingServer.stop()
			}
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
	// The tabs' pages go with the window's own, each at once.
	tabsGone := make(chan struct{})
	go func() {
		tabs.allGo(window, pageLeaveWait)
		close(tabsGone)
	}()
	letPageGo(window, pageLeaveWait, func() {
		go func() {
			<-tabsGone
			onMain(func() {
				if !hideWhileGoing {
					window.Hide()
				}
				end()
			})
		}()
	})
	return false
}

// keepWindowPage names the app window whose page goes first as the app ends.
func keepWindowPage(window *application.WebviewWindow) { leavingWindow = window }
