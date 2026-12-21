//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit

#include <stdbool.h>
#include <stdlib.h>

void leafenServiceBar(void *window, bool shown, const char *name, const char *start, const char *services, const char *onWeb);
void leafenSwitchServiceIcon(double box, double first, double step, double diameter, int across);
void leafenWindowTheme(void *window, bool dark);
void leafenPageZoom(void *window, double zoom);
double leafenPageZoomOf(void *window);
void leafenReloadPast(void *window);
*/
import "C"

import (
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The Mac app's window opens the services in itself (service_window.go),
// its title bar drawn here.

// plainWindowTitle is the window's title on its start screen.
const plainWindowTitle = "Leafen"

// The bar draws the app's one drawing of the way back to the start screen.
func init() {
	icon := switchServiceIcon
	C.leafenSwitchServiceIcon(C.double(icon.box), C.double(icon.first), C.double(icon.step), C.double(icon.diameter), C.int(icon.across))
}

// drawServiceBar draws the app window's title bar for the service its page
// shows, or the plain one for none (service_window_darwin.m); on the main
// thread.
func drawServiceBar(window *application.WebviewWindow, words *ServiceBarWords) {
	native := window.NativeWindow()
	if native == nil {
		return
	}
	if words == nil {
		window.SetTitle(plainWindowTitle)
		C.leafenServiceBar(native, false, nil, nil, nil, nil)
		return
	}
	name, start, services := C.CString(words.Name), C.CString(words.Start), C.CString(words.Services)
	onWeb := C.CString(words.OnWeb)
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(start))
	defer C.free(unsafe.Pointer(services))
	defer C.free(unsafe.Pointer(onWeb))
	window.SetTitle(words.Name)
	C.leafenServiceBar(native, true, name, start, services, onWeb)
}

// leafenServiceBarPressed takes a press of the title bar's buttons, by
// their tags (barToServices…, service_window_darwin.m).
//
//export leafenServiceBarPressed
func leafenServiceBarPressed(button C.int) {
	go pressBar(int(button))
}

// followWindowPage has the title bar keep up with the window's page: its
// theme from the first and what it shows as the page loads again
// (serviceBarKeptThrough), with the mark every page of the window carries.
func followWindowPage(window *application.WebviewWindow) {
	var first sync.Once
	window.OnWindowEvent(events.Mac.WebViewDidCommitNavigation, func(*application.WindowEvent) {
		first.Do(func() {
			matchLastTheme(window)
			onMain(func() { markWindowPages(window) })
		})
		serviceBar.pageLoads(window)
	})
}

// pageZoom is the zoom of the page the window shows: each tab has its own.
func pageZoom(window *application.WebviewWindow) float64 {
	if native := window.NativeWindow(); native != nil {
		return float64(C.leafenPageZoomOf(native))
	}
	return 1
}

// loadShownAgain loads the page the window shows again past what is kept.
func loadShownAgain(window *application.WebviewWindow) {
	onMain(func() {
		if native := window.NativeWindow(); native != nil {
			C.leafenReloadPast(native)
		}
	})
}

// setPageZoom gives the window's page a zoom as a browser does: the page
// laid out again at that size, a pinch's magnification gone.
func setPageZoom(window *application.WebviewWindow, zoom float64) {
	if native := window.NativeWindow(); native != nil {
		C.leafenPageZoom(native, C.double(zoom))
	}
}

// matchWindowTheme draws the app window's title bar light or dark as its
// page is.
func matchWindowTheme(window *application.WebviewWindow, dark bool) {
	if native := window.NativeWindow(); native != nil {
		C.leafenWindowTheme(native, C.bool(dark))
	}
}
