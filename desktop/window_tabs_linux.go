//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0

#include <stdbool.h>
#include <stdlib.h>

bool leafenDressTabWindow(void *window);
bool leafenTabsButtonsAtStart(void *window);
bool leafenMakeTab(void *window, unsigned int number, const char *id, const char *address, const char **own, const char *watch, const char *first,
	const char *store, bool empty);
void leafenShowTab(void *window, const char *id);
void leafenRemoveTab(void *window, const char *id);
void leafenTabGo(void *window, const char *id, const char *address);
void leafenTabRun(void *window, const char *id, const char *script);
void leafenEndComposing(void *window, const char *id);
void leafenKnowCanvas(const char *script);
*/
import "C"

import (
	"errors"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// What the Linux app does its own way for the window's tabs (window_tabs.go):
// each web view is WebKitGTK's, made in window_tabs_linux.c and heard in
// window_tabs_linux_pages.c, and what opens over the window is GTK's
// (window_tabs_linux_over.go). Every one is called on the main thread but
// tabMemory, computerMemory, watchMemoryShort (window_tabs_linux_memory.go),
// showTabMenu and askOverWindow, which wait for it themselves.

// windowHasTabs says whether the window has tabs here.
const windowHasTabs = true

// ownPageOrigin is where the app's own pages are.
const ownPageOrigin = "wails://localhost"

// What Wails has each frame of its own web views' pages start with on Linux:
// a page's request to the app that carries a file ends WebKitGTK without the
// first, and the second keeps a frame in a page from speaking as the page
// (GHSA-2p5f-2gx8-mh8m). They are Wails' own, so the app's other web views
// keep up with them.
//
//go:linkname wailsBlobBodies github.com/wailsapp/wails/v3/pkg/application.linuxBlobBodyFetchShimJS
var wailsBlobBodies string

//go:linkname wailsFrameGuard github.com/wailsapp/wails/v3/pkg/application.linuxChildFrameGuardJS
var wailsFrameGuard string

// onTab calls do with the window's own and a tab's id for C.
func onTab(window *application.WebviewWindow, id string, do func(native unsafe.Pointer, id *C.char)) {
	native := window.NativeWindow()
	if native == nil {
		return
	}
	name := C.CString(id)
	defer C.free(unsafe.Pointer(name))
	do(native, name)
}

// dressTabWindow lays the window out for its tabs: the row in its title bar,
// beside the window's own buttons, the window's own page under it.
func dressTabWindow(window *application.WebviewWindow) {
	native := window.NativeWindow()
	if native == nil || !bool(C.leafenDressTabWindow(native)) {
		return
	}
	canvas := C.CString("(" + pageCanvas + ")()")
	C.leafenKnowCanvas(canvas)
	C.free(unsafe.Pointer(canvas))
	ground := lastWindowBackground()
	matchWindowTheme(window, groundIsDark(ground) && ground.Alpha > 0 || ground.Alpha == 0 && application.Get().Env.IsDarkMode())
	_ = makeTabView(window, tabRowOpening())
}

// tabsRoom is which end of the row the window's buttons are at: the row's web
// view ends before them, so they cover none of it.
func tabsRoom(window *application.WebviewWindow) TabsRoom {
	if native := window.NativeWindow(); native != nil && bool(C.leafenTabsButtonsAtStart(native)) {
		return TabsRoom{Buttons: "start"}
	}
	return TabsRoom{Buttons: "end"}
}

// makeTabView makes a tab's web view, hidden, or the row's, and has it load
// its address.
func makeTabView(window *application.WebviewWindow, opening tabOpening) error {
	address, first := C.CString(opening.address), C.CString(opening.first)
	defer C.free(unsafe.Pointer(address))
	defer C.free(unsafe.Pointer(first))
	var own **C.char
	if opening.own {
		scripts, free := cPaths([]string{
			ownPageRuntime(`(message) => window.webkit.messageHandlers.external.postMessage(message)`), wailsBlobBodies, wailsFrameGuard,
		})
		defer free()
		own = scripts
	}
	var watch *C.char
	if opening.id != tabRow {
		watch = C.CString(tabWatchScript(`(text) => window.webkit.messageHandlers.leafenTab.postMessage(text)`))
		defer C.free(unsafe.Pointer(watch))
	}
	if opening.store != "" && !tabStoreName.MatchString(opening.store) {
		return errors.New("a tab's store has another name")
	}
	store := C.CString(opening.store)
	defer C.free(unsafe.Pointer(store))
	made := false
	onTab(window, opening.id, func(native unsafe.Pointer, id *C.char) {
		made = bool(C.leafenMakeTab(native, C.uint(window.ID()), id, address, own, watch, first, store, C.bool(opening.empty)))
	})
	if !made {
		return errors.New("the tab's web view couldn't be made")
	}
	return nil
}

// showTabView shows a tab's web view over the others, with the keys; "" hides
// them all, the window's own page seen; an id whose web view isn't there yet
// hides that page too, the window's ground alone seen while the tab opens.
func showTabView(window *application.WebviewWindow, id string) {
	onTab(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenShowTab(native, id) })
}

// removeTabView lets go of a tab's web view.
func removeTabView(window *application.WebviewWindow, id string) {
	onTab(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenRemoveTab(native, id) })
}

// tabViewGo has a tab's web view go to an address.
func tabViewGo(window *application.WebviewWindow, id, address string) {
	to := C.CString(address)
	defer C.free(unsafe.Pointer(to))
	onTab(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenTabGo(native, id, to) })
}

// tabViewRun runs a script in a tab's page, in the page's own world.
func tabViewRun(window *application.WebviewWindow, id, script string) {
	text := C.CString(script)
	defer C.free(unsafe.Pointer(text))
	onTab(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenTabRun(native, id, text) })
}

// tabViewLeaves: WebKitGTK runs a hidden page's scripts as they come.
func tabViewLeaves(*application.WebviewWindow, string) {}

// endTabComposing ends text still being composed in a tab, or in the page
// shown for "", as it stands.
func endTabComposing(window *application.WebviewWindow, id string) {
	onTab(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenEndComposing(native, id) })
}

// ---- What a tab's web view tells (window_tab_hears.go) ----

//export leafenTabGoes
func leafenTabGoes(id, address *C.char, link, newTab, redirected, script C.int) C.int {
	if tabGoes(C.GoString(id), C.GoString(address), link != 0, newTab != 0, redirected != 0, script != 0) {
		return 1
	}
	return 0
}

//export leafenTabAsksWindow
func leafenTabAsksWindow(id, address *C.char, pressed C.int) C.int {
	if tabAsksWindow(C.GoString(id), C.GoString(address), pressed != 0) {
		return 1
	}
	return 0
}

//export leafenTabHeard
func leafenTabHeard(id, text *C.char) { tabHeard(C.GoString(id), C.GoString(text)) }

//export leafenTabWent
func leafenTabWent(id, address *C.char) { tabWent(C.GoString(id), C.GoString(address)) }

//export leafenTabLoaded
func leafenTabLoaded(id, address *C.char) { tabLoaded(C.GoString(id), C.GoString(address)) }

//export leafenTabDied
func leafenTabDied(id *C.char) { tabDied(C.GoString(id)) }

//export leafenTabFailed
func leafenTabFailed(id *C.char) { tabFailed(C.GoString(id)) }

//export leafenTabOnlySaved
func leafenTabOnlySaved(id *C.char) { tabOnlySaved(C.GoString(id)) }

// leafenRowDark has the window drawn light or dark as its row is.
//
//export leafenRowDark
func leafenRowDark(dark C.int) {
	if window := links.appWindow(); window != nil {
		matchWindowTheme(window, dark != 0)
	}
}

// leafenTabKey takes a key of the tabs' (tabKeys), pressed with modifiers,
// before the page hears it or once its page let it by; says whether it is one.
//
//export leafenTabKey
func leafenTabKey(key *C.char, control, alt, shift, pageLetBy C.int) C.int {
	pressed := C.GoString(key)
	for _, held := range []struct {
		down C.int
		name string
	}{{shift, "Shift+"}, {alt, "Alt+"}, {control, "Ctrl+"}} {
		if held.down != 0 {
			pressed = held.name + pressed
		}
	}
	for _, each := range tabKeys {
		keys := each.keys
		if pageLetBy != 0 {
			keys = each.pageFirst
		}
		for _, known := range keys {
			if known == pressed {
				keyOfTableDoes(each.does)
				return 1
			}
		}
	}
	return 0
}

// groundIsDark says whether words on a ground are light.
func groundIsDark(ground application.RGBA) bool {
	return int(ground.Red)*299+int(ground.Green)*587+int(ground.Blue)*114 < 128*1000
}
