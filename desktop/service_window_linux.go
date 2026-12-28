//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0

#include <stdbool.h>
#include <stdlib.h>

void leafenHearWindowKeys(void *window);
void leafenTabsTheme(void *window, bool dark, unsigned int ground);
void leafenPageSteps(void *window, bool forward);
double leafenPageZoom(void *window);
void leafenZoomPage(void *window, double zoom);
void leafenSystemDark(bool dark);
void leafenFrontToken(void *window, const char *token);
*/
import "C"

import (
	"math"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The Linux app's window: its title bar is the row of its tabs, beside GTK's
// own window buttons (window_tabs_linux.go), and its keys are those a browser
// answers itself.

// The app's window is made hidden and shows once it has its title bar, which
// GTK gives a window only before it is drawn: windowShows is whether it then
// shows, and windowDressed that it has it.
var (
	windowShows   bool
	windowDressed sync.Once
)

// newAppWindow makes the app's window; on Linux hidden until it has its title
// bar (dressAppWindow).
func newAppWindow(desktop *application.App, options application.WebviewWindowOptions) *application.WebviewWindow {
	windowShows = !options.Hidden
	options.Hidden = true
	// Wails answers Ctrl+Z and Ctrl+Shift+Z with the web view's own undo and
	// redo beside the page's, which undid twice: an answer here that does
	// nothing leaves them to the page.
	for _, key := range []string{"Ctrl+Z", "Ctrl+Shift+Z"} {
		desktop.KeyBinding.Add(key, func(application.Window) {})
	}
	return desktop.Window.NewWithOptions(options)
}

// dressAppWindow gives the app's window its title bar and its own keys, then
// shows it where it starts shown; on the main thread.
func dressAppWindow(window *application.WebviewWindow) {
	windowDressed.Do(func() {
		dressForTabs(window)
		C.leafenHearWindowKeys(window.NativeWindow())
		go followSystemDark()
		application.Get().Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) { followSystemDark() })
		if windowShows {
			window.Show()
		}
		dropFrontToken()
	})
}

// followSystemDark has the pages and the app's dialogs know the desktop's
// dark style (prefers-color-scheme), which GTK doesn't follow by itself.
func followSystemDark() {
	dark := application.Get().Env.IsDarkMode()
	onMain(func() { C.leafenSystemDark(C.bool(dark)) })
}

// takeFrontToken gives the window the token a second start handed over, which
// its next showing comes in front with (app_take_front_linux.go).
func takeFrontToken(window *application.WebviewWindow) {
	token := frontTokenKept.Swap(nil)
	if token == nil {
		return
	}
	application.InvokeSync(func() {
		if native := window.NativeWindow(); native != nil {
			text := C.CString(*token)
			defer C.free(unsafe.Pointer(text))
			C.leafenFrontToken(native, text)
		}
	})
}

// drawServiceBar: the row of tabs says what the window shows.
func drawServiceBar(*application.WebviewWindow, *ServiceBarWords) {}

// matchWindowTheme draws the app's window light or dark as its pages are, over
// the ground they last said (appearance.go) — or over a plain light or dark
// one where that was said in the other, or never — on the main thread.
func matchWindowTheme(window *application.WebviewWindow, dark bool) {
	ground := lastWindowBackground()
	if ground.Alpha == 0 || groundIsDark(ground) != dark {
		ground = application.RGBA{Red: 255, Green: 255, Blue: 255}
		if dark {
			ground = application.RGBA{Red: 25, Green: 25, Blue: 25}
		}
	}
	if native := window.NativeWindow(); native != nil {
		C.leafenTabsTheme(native, C.bool(dark), C.uint(uint32(ground.Red)<<16|uint32(ground.Green)<<8|uint32(ground.Blue)))
	}
}

// followWindowPage: the title bar keeps up with the window's page from its
// web view, followed as the first page starts loading (new_window_linux.go).
func followWindowPage(*application.WebviewWindow) {}

// serviceShown: the Linux app has no menu bar to keep in step.
func (*Background) serviceShown(bool) {}

// pageServices are what the pages in the Linux app's window ask of the app:
// their right press's menu (text_menu_linux.go). They save a PDF through
// their print window, as in a browser, on the paper they say
// (print_sheet_linux.go).
func pageServices() []application.Service {
	return []application.Service{application.NewService(&TextMenu{}), application.NewService(&PrintSheet{})}
}

// The page's zoom steps by 0.1 between these, as a browser's does.
const (
	windowZoomStep  = 0.1
	windowZoomLeast = 0.5
	windowZoomMost  = 4.9
)

// What a key of the window's own asks (service_window_linux.c).
const (
	windowKeyReload = iota
	windowKeyReloadAll
	windowKeyBack
	windowKeyForward
	windowKeyFullScreen
	windowKeyZoomIn
	windowKeyZoomOut
	windowKeyZoomReset
)

// leafenWindowKey answers the app window's keys that a browser answers
// itself, for the page it shows: loading it again (F5; with Ctrl or Shift, or
// Ctrl+Shift+R, past what is kept; Ctrl+R where the page lets it by,
// reloadKey), going back and forward (Alt+← →), its zoom (Ctrl+= or +,
// Ctrl+-, Ctrl+0) and the whole screen (F11). The page hears none of them;
// the tabs' own are window_tab_keys_other.go's, and every other key stays the
// page's.
//
//export leafenWindowKey
func leafenWindowKey(key C.int) {
	window := links.appWindow()
	if window == nil {
		return
	}
	go onMain(func() {
		native := window.NativeWindow()
		if native == nil {
			return
		}
		switch key {
		case windowKeyReload:
			reloadPage(window)
		case windowKeyReloadAll:
			loadPageAgain(window)
		case windowKeyBack:
			C.leafenPageSteps(native, C.bool(false))
		case windowKeyForward:
			C.leafenPageSteps(native, C.bool(true))
		case windowKeyFullScreen:
			window.ToggleFullscreen()
		case windowKeyZoomIn:
			zoomPage(window, float64(C.leafenPageZoom(native))+windowZoomStep)
		case windowKeyZoomOut:
			zoomPage(window, float64(C.leafenPageZoom(native))-windowZoomStep)
		case windowKeyZoomReset:
			zoomPage(window, 1)
		}
	})
}

// reloadByKey loads the page shown again for Ctrl+R (reloadKey).
func reloadByKey(window *application.WebviewWindow) { reloadPage(window) }

// zoomPage gives the page the window shows a zoom, kept to tenths: each tab
// has its own, and the row keeps its size.
func zoomPage(window *application.WebviewWindow, zoom float64) {
	C.leafenZoomPage(window.NativeWindow(), C.double(math.Round(min(windowZoomMost, max(windowZoomLeast, zoom))*10)/10))
}
