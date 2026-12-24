//go:build linux && !android

package main

/*
#include <stdbool.h>
#include <stdlib.h>

void leafenLocationSaid(void *request, bool yes);
*/
import "C"

import "unsafe"

// What a page in the Linux app's windows asks to use is asked here, for
// every web view the app has (page_asks_linux.c), and answered by the app's
// rule (page_asks.go).

// leafenPageAsks answers what a page at an address asks for (pageAskAnswer).
// WebKit doesn't say which frame in the page asks, so a frame is answered as
// the page — but WebKit asks no one for the location of a frame with no
// origin of its own, as an installed app's in the app's own pages is
// (web/src/components/apps, sandboxed without its origin), nor of another
// site's frame the page doesn't let ask (its allow): it refuses those itself,
// as it does on a Mac, so the location still goes to the pages of the app's
// own and of its servers alone.
//
//export leafenPageAsks
func leafenPageAsks(asks C.int, address *C.char) C.int {
	return C.int(pageAskAnswer(int(asks), C.GoString(address)))
}

// leafenPageAskWord gives one of the app's own words in the window's
// language, the site of the page at an address set in where it has one; the
// caller frees it.
//
//export leafenPageAskWord
func leafenPageAskWord(key, address *C.char) *C.char {
	words := currentWords()
	return C.CString(words.say(C.GoString(key), "site", pageSite(words, C.GoString(address))))
}

// leafenAskLocation has the person asked whether the server at a page's
// address may have the location, and answers the request, held for it, on the
// main thread.
//
//export leafenAskLocation
func leafenAskLocation(request unsafe.Pointer, address *C.char) {
	askForLocation(C.GoString(address), func(yes bool) {
		onMain(func() { C.leafenLocationSaid(request, C.bool(yes)) })
	})
}
