//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit
#include <stdbool.h>
void leafenPageSlowed(void *window, bool slowed);
void leafenPagesSending(bool sending);
void leafenLetPagesBeKeptGoing(void);
*/
import "C"

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Every web view the app makes may be kept going: made so before the first
// window (page_sending_darwin.m).
func init() {
	C.leafenLetPagesBeKeptGoing()
}

// pagesSendingLinger is how long the app keeps its pages going after the last
// page that held changes to send let go: the page a closing tab's changes
// pass to says it holds them a moment after that tab's page went.
const pagesSendingLinger = 15 * time.Second

// pagesSending are the windows whose page holds changes to send
// (page_sending_desktop.go), each with the stop of hearing its page go, and
// whether the app keeps its pages going.
var pagesSending struct {
	mu     sync.Mutex
	held   map[uint]func()
	going  bool
	linger *time.Timer
}

// holdPageSending notes whether a window's page holds changes to send. While
// any page does, every page of the app is kept out of WebKit's slowing of a
// page no window shows, and the app out of App Nap (page_sending_darwin.m):
// any open page may be the one that sends them — what a closed tab left goes
// with one of the tabs open — and a page already slowed would hear too late
// that it should. A page that loads in its place (another address, a
// reload, the blank page a closed tab's page goes to), whose page stops or
// whose window closes is let go: the new page says so itself if it holds
// any. Once none holds, the pages are slowed again as WebKit had them after
// pagesSendingLinger.
func holdPageSending(window *application.WebviewWindow, sending bool) {
	pagesSending.mu.Lock()
	defer pagesSending.mu.Unlock()
	if pagesSending.held == nil {
		pagesSending.held = map[uint]func(){}
	}
	id := window.ID()
	stopHearing, held := pagesSending.held[id]
	switch {
	case sending && !held:
		letGo := func(*application.WindowEvent) { holdPageSending(window, false) }
		stopCommit := window.OnWindowEvent(events.Mac.WebViewDidCommitNavigation, letGo)
		stopEnded := window.OnWindowEvent(events.Mac.WebViewWebContentProcessDidTerminate, letGo)
		stopClosed := window.OnWindowEvent(events.Mac.WindowWillClose, letGo)
		pagesSending.held[id] = func() { stopCommit(); stopEnded(); stopClosed() }
	case !sending && held:
		delete(pagesSending.held, id)
		stopHearing()
	}
	if len(pagesSending.held) > 0 {
		if pagesSending.linger != nil {
			pagesSending.linger.Stop()
			pagesSending.linger = nil
		}
		if sending {
			// Each page that says it holds keeps every page going, those opened since too.
			pagesSending.going = true
			keepPagesGoing(true)
		}
		return
	}
	if pagesSending.going && pagesSending.linger == nil {
		pagesSending.linger = time.AfterFunc(pagesSendingLinger, func() {
			pagesSending.mu.Lock()
			defer pagesSending.mu.Unlock()
			pagesSending.linger = nil
			if len(pagesSending.held) > 0 || !pagesSending.going {
				return
			}
			pagesSending.going = false
			keepPagesGoing(false)
		})
	}
}

// keepPagesGoing takes every page of the app out of WebKit's slowing and the
// app out of App Nap, or puts back what WebKit had.
func keepPagesGoing(going bool) {
	onMain(func() {
		C.leafenPagesSending(C.bool(going))
		app := application.Get()
		if app == nil {
			return
		}
		for _, each := range app.Window.GetAll() {
			if window, ok := each.(*application.WebviewWindow); ok {
				if native := window.NativeWindow(); native != nil {
					C.leafenPageSlowed(native, C.bool(!going))
				}
			}
		}
	})
}
