//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// answersEmpty has the app itself answer what the web view asks for, all of
// it, with an empty page: one opened for what a store keeps at an address
// (window_tab_carries.go) is at that address, and nothing is asked there.
func (view *tabView) answersEmpty() {
	environment := wailsPart(view.window, "environment", "*edge.ICoreWebView2Environment")
	filter, err := windows.UTF16PtrFromString("*")
	words, headersErr := windows.UTF16PtrFromString("Content-Type: text/html; charset=utf-8\r\nCache-Control: no-store")
	reason, reasonErr := windows.UTF16PtrFromString("OK")
	if environment == nil || err != nil || headersErr != nil || reasonErr != nil {
		return
	}
	hearEvent(view.webView, coreWebView2AddWebResourceRequested, &iidWebResourceRequestedHandler, func(args *comObject) {
		var response *comObject
		if environment.call(environmentCreateWebResourceResponse, 0, 200, uintptr(unsafe.Pointer(reason)), uintptr(unsafe.Pointer(words)),
			uintptr(unsafe.Pointer(&response))) != 0 || response == nil {
			return
		}
		args.call(webResourceArgsPutResponse, uintptr(unsafe.Pointer(response)))
		response.release()
	})
	view.webView.call(coreWebView2AddWebResourceRequestedFilter, uintptr(unsafe.Pointer(filter)), webResourcesAll)
}
