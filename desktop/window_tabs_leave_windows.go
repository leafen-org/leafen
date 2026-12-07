//go:build windows

package main

import "github.com/wailsapp/wails/v3/pkg/events"

// pageLoadedEvent is a tab's web view having loaded a page (window_tabs_leave.go).
var pageLoadedEvent = events.Windows.WebViewNavigationCompleted

// computerEnding: Windows ends the app with the computer by its own message,
// not by asking it to end.
func computerEnding() bool { return false }
