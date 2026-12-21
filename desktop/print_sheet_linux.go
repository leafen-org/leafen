//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 gtk4-unix-print webkitgtk-6.0

#include <stdbool.h>

bool leafenPrintNextOn(void *window, double width, double height, double margin);
*/
import "C"

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// PrintSheet is told what a page prints on next
// (web/src/lib/webKitPrintWindow.ts): WebKitGTK reads no @page, so its print
// window would open on the paper of the computer's language.
type PrintSheet struct{}

// Next has the asking window's next print window open on a sheet of a size,
// its margin all round, in points.
func (*PrintSheet) Next(ctx context.Context, width, height, margin float64) error {
	window, _ := ctx.Value(application.WindowKey).(application.Window)
	const least, most = 18, 14400
	if window == nil || width < least || height < least || width > most || height > most || margin < 0 || 2*margin >= min(width, height) {
		return errors.New("no window asked, or no such sheet")
	}
	if !application.InvokeSyncWithResult(func() bool {
		native := window.NativeWindow()
		return native != nil && bool(C.leafenPrintNextOn(native, C.double(width), C.double(height), C.double(margin)))
	}) {
		return errors.New("the window has no page")
	}
	return nil
}
