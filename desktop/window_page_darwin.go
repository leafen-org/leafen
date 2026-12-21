//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit

#include <stdlib.h>

void leafenMarkWindowPages(void *window);
void leafenEditShownPage(void *window, const char *command);
*/
import "C"

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// markWindowPages has every page the window shows carry the app window's
// mark (shared-web/src/appWindow.ts); on the main thread.
func markWindowPages(window *application.WebviewWindow) {
	if native := window.NativeWindow(); native != nil {
		C.leafenMarkWindowPages(native)
	}
}

// editShownPage sends an editing command of the menu bar's to the page the
// window shows (app_menu_page_darwin.go edits), where that is a server's, which
// hears none of the app's events; on the main thread.
func editShownPage(window *application.WebviewWindow, command string) {
	native := window.NativeWindow()
	if native == nil {
		return
	}
	name := C.CString(command)
	defer C.free(unsafe.Pointer(name))
	C.leafenEditShownPage(native, name)
}
