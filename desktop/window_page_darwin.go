//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework WebKit

void leafenMarkWindowPages(void *window);
*/
import "C"

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// markWindowPages has every page the window shows carry the app window's
// mark (shared-web/src/appWindow.ts); on the main thread.
func markWindowPages(window *application.WebviewWindow) {
	if native := window.NativeWindow(); native != nil {
		C.leafenMarkWindowPages(native)
	}
}
