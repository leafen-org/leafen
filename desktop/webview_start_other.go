//go:build !windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Elsewhere a tab's web view is made without the window's thread waiting
// for it (webview_start_windows.go).

func newTabViewWindow(options application.WebviewWindowOptions) *application.WebviewWindow {
	return application.Get().Window.NewWithOptions(options)
}

func watchWebViewStarts(func(error)) {}

// appPanic: Wails' own handler takes every panic.
var appPanic func(*application.PanicDetails)
