//go:build linux && !android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// holdPageSending holds nothing on Linux, where the pages don't ask it
// (web/src/lib/pageSending.ts).
func holdPageSending(*application.WebviewWindow, bool) {}
