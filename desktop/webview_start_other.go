//go:build !windows

package main

// Elsewhere Wails says itself why a window's web view didn't start
// (webview_start_windows.go).
func watchWebViewStarts(func(error)) {}
