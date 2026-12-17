//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit

#include <stdbool.h>

void leafenGuardPageMessages(void);
*/
import "C"

// A page's message to the app (WebKit's message handler, which Wails
// answers for every window and pop-up) is taken from the app's own pages
// alone (app_runtime_guard.go, app_runtime_guard_darwin.m); set once, before
// the first window.
func init() {
	C.leafenGuardPageMessages()
}

// leafenOwnPageMessage says whether a message came from one of the app's
// own pages, by the origin of the frame that posted it.
//
//export leafenOwnPageMessage
func leafenOwnPageMessage(origin *C.char) C.bool {
	return C.bool(ownPageMessage(C.GoString(origin)))
}
