//go:build windows

package main

import (
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// A file saved from a page has WebView2 open its list of downloads over the
// window's corner, a window of the browser's own, which comes in front and
// takes the keys: what was typed next went to the list and was lost, till it
// was closed. The app's window comes back in front once the list is open, its
// page with the keys; the list stays where it is, to be pressed.

const (
	coreWebView2GetDownloadsOpen = 90 // ICoreWebView2_9
	// How often it is looked whether the list has come, and how many times: a
	// slow computer takes seconds to.
	downloadsLook  = 50 * time.Millisecond
	downloadsLooks = 100
)

var iidWebView9 = windows.GUID{Data1: 0x4d7b2eab, Data2: 0x9fdc, Data3: 0x468d, Data4: [8]byte{0xb9, 0x98, 0xa9, 0x26, 0x0b, 0x5e, 0xd6, 0x51}}

// keysBackFromDownloads gives the keys back to the page a download began in
// once the list it opens has taken them.
func (view *tabView) keysBackFromDownloads(looks int) {
	time.AfterFunc(downloadsLook, func() {
		onMain(func() {
			window := links.appWindow()
			if window == nil || view.gone || view != shownTabView() {
				return
			}
			// The person may have gone to another app meanwhile, whose window
			// stays in front: the list is a window of the app's.
			hwnd, front := hwndOf(window), w32.GetForegroundWindow()
			switch {
			case front != hwnd && w32.GetWindow(front, w32.GW_OWNER) == hwnd && view.downloadsOpen():
				w32.SetForegroundWindow(hwnd)
				keysAfterPress(window)
			case looks > 0:
				view.keysBackFromDownloads(looks - 1)
			}
		})
	})
}

// downloadsOpen says whether the list of downloads is open over the page.
func (view *tabView) downloadsOpen() bool {
	fuller := view.webView.comAs(&iidWebView9)
	if fuller == nil {
		return false
	}
	defer fuller.release()
	var open int32
	fuller.call(coreWebView2GetDownloadsOpen, uintptr(unsafe.Pointer(&open)))
	return open != 0
}
