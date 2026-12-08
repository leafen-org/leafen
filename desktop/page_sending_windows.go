//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// holdPageSending holds nothing on Windows: there the app's pages sent the
// 30,000 lines a closed tab left in under half a minute, the server away
// meanwhile too (2026-12-07), WebView2 not slowing them as WebKit does a Mac
// app's.
func holdPageSending(*application.WebviewWindow, bool) {}
