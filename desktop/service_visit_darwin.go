//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit

#include <stdbool.h>
#include <stdlib.h>

char *leafenPageAddress(void *window);
void leafenAskPageHolds(void *window, int asked);
void leafenFollowPageGround(void *window, bool on);
void leafenMarkWindowPages(void *window);
void leafenEditVisitPage(void *window, const char *command);
*/
import "C"

import (
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The Mac app's window goes to the services beside the pages itself
// (service_visit.go), its web view drawn by WebKit as Safari's.

// pageAnswerWait is the most the app waits for the page to say whether it
// holds something unsent: a page that doesn't answer by then holds nothing
// it could still send.
const pageAnswerWait = 2 * time.Second

// pageAddress is the address of the window's page now.
func pageAddress(window *application.WebviewWindow) string {
	native := window.NativeWindow()
	if native == nil {
		return ""
	}
	address := C.leafenPageAddress(native)
	if address == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(address))
	return C.GoString(address)
}

// The page's answers waited for, by the ask's number.
var pageAnswers = struct {
	mu      sync.Mutex
	next    int
	waiting map[int]chan bool
}{waiting: map[int]chan bool{}}

// pageHolds says whether the window's page holds something unsent, as it
// would ask a browser closing it (service_visit_darwin.m).
func pageHolds(window *application.WebviewWindow) bool {
	native := window.NativeWindow()
	if native == nil {
		return false
	}
	answer := make(chan bool, 1)
	pageAnswers.mu.Lock()
	pageAnswers.next++
	asked := pageAnswers.next
	pageAnswers.waiting[asked] = answer
	pageAnswers.mu.Unlock()
	defer func() {
		pageAnswers.mu.Lock()
		delete(pageAnswers.waiting, asked)
		pageAnswers.mu.Unlock()
	}()
	onMain(func() { C.leafenAskPageHolds(native, C.int(asked)) })
	select {
	case holds := <-answer:
		return holds
	case <-time.After(pageAnswerWait):
		return false
	}
}

//export leafenPageHeld
func leafenPageHeld(asked C.int, holds C.bool) {
	pageAnswers.mu.Lock()
	answer := pageAnswers.waiting[int(asked)]
	pageAnswers.mu.Unlock()
	if answer != nil {
		select {
		case answer <- bool(holds):
		default:
		}
	}
}

// followPageGround has the title bar draw itself light or dark as a visit's
// page is, which can't say so as the window's own page does (setSystemBars);
// on the main thread.
func followPageGround(window *application.WebviewWindow, on bool) {
	if native := window.NativeWindow(); native != nil {
		C.leafenFollowPageGround(native, C.bool(on))
	}
}

// markWindowPages has every page the window shows carry the app window's
// mark (service_visit.go); on the main thread.
func markWindowPages(window *application.WebviewWindow) {
	if native := window.NativeWindow(); native != nil {
		C.leafenMarkWindowPages(native)
	}
}

// editVisitPage sends an editing command of the menu bar's to a visit's page
// (app_menu_page_darwin.go edits), which hears none of the app's events; on
// the main thread.
func editVisitPage(window *application.WebviewWindow, command string) {
	native := window.NativeWindow()
	if native == nil {
		return
	}
	name := C.CString(command)
	defer C.free(unsafe.Pointer(name))
	C.leafenEditVisitPage(native, name)
}

// leafenVisitGoes decides a navigation of a window's whole page during a
// visit (visitGoes); any window's but the app's is left to the other rules.
//
//export leafenVisitGoes
func leafenVisitGoes(native unsafe.Pointer, address *C.char, link, newTab C.bool) C.int {
	window := links.appWindow()
	if window == nil || window.NativeWindow() != native {
		return visitLeaves
	}
	return C.int(visitGoes(window, C.GoString(address), bool(link), bool(newTab)))
}

// leafenVisitFailed hears that the window's page couldn't go where it was
// sent: a visit that never reached the server ends where the window stayed.
//
//export leafenVisitFailed
func leafenVisitFailed(native unsafe.Pointer) {
	window := links.appWindow()
	if window == nil || window.NativeWindow() != native || !visit.visiting() {
		return
	}
	go visit.failed(window, pageAddress(window))
}
