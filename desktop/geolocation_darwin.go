//go:build darwin && !ios

package main

/*
#include <stdbool.h>

void leafenLocationSaid(int asked, bool yes);
*/
import "C"

// leafenLocationAsks answers a page's ask for the device's location on a Mac
// (geolocation_darwin.m) by the app's rule (page_asks.go), by the address of
// the page or the frame that asks.
//
//export leafenLocationAsks
func leafenLocationAsks(address *C.char) C.int {
	return C.int(pageAskAnswer(pageAskLocation, C.GoString(address)))
}

// leafenAskLocation has the person asked whether the server at an address may
// have the location, and gives what they said by the ask's number, on the
// main thread.
//
//export leafenAskLocation
func leafenAskLocation(asked C.int, address *C.char) {
	askForLocation(C.GoString(address), func(yes bool) {
		onMain(func() { C.leafenLocationSaid(asked, C.bool(yes)) })
	})
}
