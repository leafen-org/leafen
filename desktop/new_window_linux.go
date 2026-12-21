//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0

#include <stdbool.h>
#include <stdlib.h>

void leafenFollowWebView(void *window, unsigned int number, bool appWindow);
void leafenKeepCookies(void);
void leafenShowConsole(void *window);
void leafenLoadAgain(void *window);
*/
import "C"

import (
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// WebKitGTK asks the web view for a new window — a link meant for a new tab,
// window.open, in the page or any frame in it — and tells of every time its
// page goes elsewhere, and does its own with each when no one answers, as
// Wails doesn't (v3.1.0). Each window's web view is followed as its first
// page starts loading, and the answers are the app's rule (new_window.go,
// web_view_linux.c).
func routeNewWindows(window *application.WebviewWindow) {
	var first sync.Once
	window.OnWindowEvent(events.Linux.WindowLoadStarted, func(*application.WindowEvent) {
		first.Do(func() { onMain(func() { followWebView(window) }) })
	})
}

// cookiesKept has the pages' cookies outlive the app, once.
var cookiesKept sync.Once

// followWebView follows a window's web view; the app's window also takes its
// title bar and its keys then, before it first shows (service_window_linux.go).
func followWebView(window *application.WebviewWindow) {
	native := window.NativeWindow()
	if native == nil {
		return
	}
	cookiesKept.Do(func() { C.leafenKeepCookies() })
	isAppWindow := window == links.appWindow()
	C.leafenFollowWebView(native, C.uint(window.ID()), C.bool(isAppWindow))
	if isAppWindow {
		dressAppWindow(window)
	}
}

// windowNumbered is the window of a number Wails gave it.
func windowNumbered(number C.uint) *application.WebviewWindow {
	found, _ := application.Get().Window.GetByID(uint(number))
	window, _ := found.(*application.WebviewWindow)
	return window
}

// windowOpen says whether an app window is open, on screen or minimized.
func windowOpen(window application.Window) bool {
	return window.IsVisible() || window.IsMinimised()
}

// leafenNewWindowKind tells the web view what an address is (newWindowKindOf).
//
//export leafenNewWindowKind
func leafenNewWindowKind(address *C.char) C.int {
	kind, _ := newWindowKindOf(C.GoString(address))
	return C.int(kind)
}

// leafenPageLeaves tells the web view whether one of the app's pages going to
// an address by itself leaves the app (pageLeavesApp).
//
//export leafenPageLeaves
func leafenPageLeaves(address *C.char) C.int {
	if pageLeavesApp(C.GoString(address)) {
		return 1
	}
	return 0
}

// leafenOpenNewWindow opens an address outside the app or one of its pages,
// the one asked from the window of that number, once the main thread has
// gone on.
//
//export leafenOpenNewWindow
func leafenOpenNewWindow(address *C.char, number C.uint) {
	text := C.GoString(address)
	if kind, _ := newWindowKindOf(text); kind == newWindowOutside || kind == newWindowAppPage {
		window := windowNumbered(number)
		go func() {
			if window == nil {
				_ = openNewWindow(text, nil)
				return
			}
			_ = openNewWindow(text, window)
		}()
	}
}

// appWindowPages counts the pages the app's window has gone into, for the
// app's wait for its page to go or load again (app_leave_linux.go).
var appWindowPages struct{ entered atomic.Uint64 }

// leafenPageCommitted follows the app's window into a page: it is counted,
// and the title bar waits for the page to say what it shows
// (serviceBarKeptThrough).
//
//export leafenPageCommitted
func leafenPageCommitted(number C.uint, _ *C.char) {
	window := windowNumbered(number)
	if window == nil || window != links.appWindow() {
		return
	}
	appWindowPages.entered.Add(1)
	go serviceBar.pageLoads(window)
}

// openConsole opens a window's page in the web inspector (트러블슈팅 › 콘솔
// 열기).
func openConsole(window *application.WebviewWindow) {
	if native := window.NativeWindow(); native != nil {
		C.leafenShowConsole(native)
	}
}

// loadPageAgain loads a window's page again past what is kept, where Wails'
// own sends the window back to its start (v3.1.0).
func loadPageAgain(window *application.WebviewWindow) {
	if native := window.NativeWindow(); native != nil {
		C.leafenLoadAgain(native)
	}
}
