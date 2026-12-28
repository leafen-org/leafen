//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit

#include <stdbool.h>
#include <stdlib.h>

void leafenPrepareTabs(void);
bool leafenDressTabWindow(void *window, double row, double tab);
void leafenHearTabKeys(void *window);
void leafenWindowSaysPlaces(void *window);
bool leafenTabsButtonsAtEnd(void *window);
double leafenTabsRoomOf(void *window);
bool leafenMakeTab(void *window, const char *name, const char *address, const char *own, const char *watch, const char *first, const char *store, bool empty);
bool leafenStoresApart(void);
void leafenRemoveStore(const char *name);
void leafenShowTab(void *window, const char *name);
void leafenRemoveTab(void *window, const char *name);
void leafenTabGo(void *window, const char *name, const char *address);
void leafenTabRun(void *window, const char *name, const char *script);
void leafenTabLeaves(void *window, const char *name);
void leafenEndComposing(void *window, const char *name);
char *leafenTabProcesses(void *window);
unsigned long long leafenProcessMemory(int process);
unsigned long long leafenComputerMemory(void);
void leafenWatchMemory(void);
char *leafenShowTabMenu(void *window, const char *lines, double x, double y);
void leafenAskOver(void *window, int asked, const char *title, const char *detail, const char *yes, const char *no);
void leafenSetTabGrip(void *window, double left, double top, double right, double bottom);
*/
import "C"

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// What a Mac does its own way for the window's tabs (window_tabs.go): each
// web view is WebKit's, made in window_tabs_darwin.m, and what is drawn over
// the window is AppKit's (window_tabs_darwin_over.m).

// windowHasTabs says whether the window has tabs here.
const windowHasTabs = true

// ownPageOrigin is where the app's own pages are.
const ownPageOrigin = "wails://localhost"

func init() { C.leafenPrepareTabs() }

// onTabs calls do with the window's own and a text for C; on the main thread.
func onTabs(window *application.WebviewWindow, id string, do func(native unsafe.Pointer, id *C.char)) {
	native := window.NativeWindow()
	if native == nil {
		return
	}
	name := C.CString(id)
	defer C.free(unsafe.Pointer(name))
	do(native, name)
}

// dressTabWindow lays the window out for its tabs: its content to its top
// edge, the row there in the title bar's place with the window's three lights
// over it, the window's own page under it.
func dressTabWindow(window *application.WebviewWindow) {
	native := window.NativeWindow()
	if native == nil || !bool(C.leafenDressTabWindow(native, tabRowHeight, tabHeight)) {
		return
	}
	_ = makeTabView(window, tabRowOpening())
	C.leafenHearTabKeys(native)
	// As the window's own page loads, as a tab's does (window_tabs_darwin.m leafenSayPlaces).
	window.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(*application.WindowEvent) {
		onMain(func() {
			if native := window.NativeWindow(); native != nil {
				C.leafenWindowSaysPlaces(native)
			}
		})
	})
}

// tabsRoom is which end of the row the window's lights are at, and how much
// of the row they cover: none in full screen, which hides them.
func tabsRoom(window *application.WebviewWindow) TabsRoom {
	room := TabsRoom{Buttons: "start"}
	if native := window.NativeWindow(); native != nil {
		room.Room = int(C.leafenTabsRoomOf(native))
		if room.Room > 0 && bool(C.leafenTabsButtonsAtEnd(native)) {
			room.Buttons = "end"
		}
	}
	return room
}

//export leafenTabsRoomChanged
func leafenTabsRoomChanged() {
	if window := links.appWindow(); window != nil {
		tellRow(tabsRoomEvent, tabsRoom(window))
	}
}

// makeTabView makes a tab's web view, hidden, under the row, or the row's
// own, and has it load its address.
func makeTabView(window *application.WebviewWindow, opening tabOpening) error {
	address, first := C.CString(opening.address), C.CString(opening.first)
	defer C.free(unsafe.Pointer(address))
	defer C.free(unsafe.Pointer(first))
	store := C.CString(opening.store)
	defer C.free(unsafe.Pointer(store))
	var own, watch *C.char
	if opening.own {
		own = C.CString(ownPageRuntime(`(message) => window.webkit.messageHandlers.external.postMessage(message)`))
		defer C.free(unsafe.Pointer(own))
	}
	if opening.id != tabRow {
		watch = C.CString(tabWatchScript(`(text) => window.webkit.messageHandlers.leafenTab.postMessage(text)`))
		defer C.free(unsafe.Pointer(watch))
	}
	made := false
	onTabs(window, opening.id, func(native unsafe.Pointer, id *C.char) {
		made = bool(C.leafenMakeTab(native, id, address, own, watch, first, store, C.bool(opening.empty)))
	})
	if !made {
		return errors.New("the tab's web view couldn't be made")
	}
	return nil
}

// tabStoresApart says whether this Mac's WebKit keeps web views' stores apart
// by a name: from macOS 14.
func tabStoresApart() bool { return bool(C.leafenStoresApart()) }

// tabStoresGoing are those asking whether a store is removed, by its name; the
// main thread's.
var tabStoresGoing = map[string]func(removed bool){}

// removeTabStore removes a store no web view is in any more, and says whether
// it went: one whose web views' processes still end is in use.
func removeTabStore(store string, done func(removed bool)) {
	tabStoresGoing[store] = done
	name := C.CString(store)
	defer C.free(unsafe.Pointer(name))
	C.leafenRemoveStore(name)
}

//export leafenStoreRemoved
func leafenStoreRemoved(name *C.char, removed C.bool) {
	store := C.GoString(name)
	if done := tabStoresGoing[store]; done != nil {
		delete(tabStoresGoing, store)
		done(bool(removed))
	}
}

// showTabView shows a tab's web view over the others, with the keys; "" hides
// them all, the window's own page seen; an id whose web view isn't there yet
// hides that page too, the window's ground alone seen while the tab opens.
func showTabView(window *application.WebviewWindow, id string) {
	onTabs(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenShowTab(native, id) })
}

// removeTabView lets go of a tab's web view.
func removeTabView(window *application.WebviewWindow, id string) {
	onTabs(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenRemoveTab(native, id) })
}

// tabViewGo has a tab's web view go to an address.
func tabViewGo(window *application.WebviewWindow, id, address string) {
	to := C.CString(address)
	defer C.free(unsafe.Pointer(to))
	onTabs(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenTabGo(native, id, to) })
}

// tabViewRun runs a script in a tab's page, in the page's own world.
func tabViewRun(window *application.WebviewWindow, id, script string) {
	text := C.CString(script)
	defer C.free(unsafe.Pointer(text))
	onTabs(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenTabRun(native, id, text) })
}

// tabViewLeaves has a tab's page, out of sight, keep its pace while it goes:
// WebKit slows a page no window shows (page_sending_darwin.m).
func tabViewLeaves(window *application.WebviewWindow, id string) {
	onTabs(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenTabLeaves(native, id) })
}

// endTabComposing ends text still being composed in a tab, or in the page
// shown for "", as it stands.
func endTabComposing(window *application.WebviewWindow, id string) {
	onTabs(window, id, func(native unsafe.Pointer, id *C.char) { C.leafenEndComposing(native, id) })
}

// tabMemory is what each tab's page's process uses, in bytes, by the tab's
// id; a process several share is divided between them.
func tabMemory(window *application.WebviewWindow) map[string]uint64 {
	said := application.InvokeSyncWithResult(func() string {
		text := ""
		onTabs(window, "", func(native unsafe.Pointer, _ *C.char) {
			list := C.leafenTabProcesses(native)
			defer C.free(unsafe.Pointer(list))
			text = C.GoString(list)
		})
		return text
	})
	lines := strings.Split(said, "\n")
	process, sharing := map[string]int{}, map[int]uint64{}
	for at := 0; at+1 < len(lines); at += 2 {
		if number, err := strconv.Atoi(lines[at+1]); err == nil && number > 0 {
			process[lines[at]] = number
			sharing[number]++
		}
	}
	memory := map[string]uint64{}
	for id, number := range process {
		if used := uint64(C.leafenProcessMemory(C.int(number))); used > 0 {
			memory[id] = used / sharing[number]
		}
	}
	return memory
}

// computerMemory is this computer's, in bytes.
func computerMemory() uint64 { return uint64(C.leafenComputerMemory()) }

var memoryShort func(short bool)

// watchMemoryShort tells as the Mac runs short of memory, and no longer does.
func watchMemoryShort(short func(short bool)) {
	memoryShort = short
	C.leafenWatchMemory()
}

//export leafenMemoryShort
func leafenMemoryShort(now C.bool) { memoryShort(bool(now)) }

// showTabMenu shows a tab's menu as the Mac's own at a place in the row's
// page, waits for it to close and gives what the line chosen does.
func showTabMenu(window *application.WebviewWindow, parts [][]TabMenuLine, x, y float64) string {
	said, err := json.Marshal(parts)
	if err != nil {
		return ""
	}
	return application.InvokeSyncWithResult(func() string {
		lines := C.CString(string(said))
		defer C.free(unsafe.Pointer(lines))
		does := ""
		onTabs(window, "", func(native unsafe.Pointer, _ *C.char) {
			if chosen := C.leafenShowTabMenu(native, lines, C.double(x), C.double(y)); chosen != nil {
				defer C.free(unsafe.Pointer(chosen))
				does = C.GoString(chosen)
			}
		})
		return does
	})
}

// setTabGrip tells the window where its row's tabs are, which take a first
// press at once while the window is behind others (window_tabs_darwin_grip.m);
// on the main thread.
func setTabGrip(window *application.WebviewWindow, grip TabGrip) {
	if native := window.NativeWindow(); native != nil {
		C.leafenSetTabGrip(native, C.double(grip.X), C.double(grip.Y), C.double(grip.Right), C.double(grip.Bottom))
	}
}

// The answers to the questions over the window waited for, by their numbers.
var tabAsks = struct {
	mu      sync.Mutex
	asked   int
	waiting map[int]chan bool
}{waiting: map[int]chan bool{}}

// askOverWindow asks over the window and waits for the answer.
func askOverWindow(window *application.WebviewWindow, ask TabAsk) bool {
	answer := make(chan bool, 1)
	tabAsks.mu.Lock()
	tabAsks.asked++
	asked := tabAsks.asked
	tabAsks.waiting[asked] = answer
	tabAsks.mu.Unlock()
	onMain(func() {
		native := window.NativeWindow()
		if native == nil {
			answer <- false
			return
		}
		title, detail, yes, no := C.CString(ask.Title), C.CString(ask.Detail), C.CString(ask.Yes), C.CString(ask.No)
		for _, text := range []*C.char{title, detail, yes, no} {
			defer C.free(unsafe.Pointer(text))
		}
		C.leafenAskOver(native, C.int(asked), title, detail, yes, no)
	})
	closes := <-answer
	tabAsks.mu.Lock()
	delete(tabAsks.waiting, asked)
	tabAsks.mu.Unlock()
	return closes
}

//export leafenTabAsked
func leafenTabAsked(asked C.int, yes C.bool) {
	tabAsks.mu.Lock()
	answer := tabAsks.waiting[int(asked)]
	tabAsks.mu.Unlock()
	if answer != nil {
		answer <- bool(yes)
	}
}

// ---- What a tab's web view tells (window_tab_hears.go) ----

//export leafenTabGoes
func leafenTabGoes(id, address *C.char, link, newTab, redirected, script C.bool) C.bool {
	return C.bool(tabGoes(C.GoString(id), C.GoString(address), bool(link), bool(newTab), bool(redirected), bool(script)))
}

//export leafenTabAsksWindow
func leafenTabAsksWindow(id, address *C.char, pressed C.bool) C.bool {
	return C.bool(tabAsksWindow(C.GoString(id), C.GoString(address), bool(pressed)))
}

//export leafenTabHeard
func leafenTabHeard(id, text *C.char) { tabHeard(C.GoString(id), C.GoString(text)) }

//export leafenTabWent
func leafenTabWent(id, address *C.char) { tabWent(C.GoString(id), C.GoString(address)) }

//export leafenTabLoaded
func leafenTabLoaded(id, address *C.char) { tabLoaded(C.GoString(id), C.GoString(address)) }

//export leafenTabDied
func leafenTabDied(id *C.char) { tabDied(C.GoString(id)) }

//export leafenTabOnlySaved
func leafenTabOnlySaved(id *C.char) { tabOnlySaved(C.GoString(id)) }

//export leafenTabFailed
func leafenTabFailed(id *C.char) { tabFailed(C.GoString(id)) }

// leafenTabKeyOf is what a key pressed with ⌘ does for the tabs before the
// page hears it, for the caller to free; nil for none of theirs.
//
//export leafenTabKeyOf
func leafenTabKeyOf(key *C.char, control, option, shift C.bool) *C.char {
	pressed := ""
	if shift {
		pressed += "Shift+"
	}
	if control {
		pressed += "Ctrl+"
	}
	if option {
		pressed += "Alt+"
	}
	pressed += "Cmd+" + C.GoString(key)
	for _, each := range tabKeys {
		for _, known := range each.keys {
			if known == pressed {
				return C.CString(each.does)
			}
		}
	}
	return nil
}

//export leafenTabKeyPressed
func leafenTabKeyPressed(does *C.char) { tabKeyPressed(C.GoString(does)) }
