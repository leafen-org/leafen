//go:build windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/events"
)

// pageLoadedEvent is a tab's web view having loaded a page (window_tabs_leave.go).
var pageLoadedEvent = events.Windows.WebViewNavigationCompleted

// computerEnding: Windows ends the app with the computer by its own message,
// not by asking it to end.
func computerEnding() bool { return false }

// pagesGoing: Windows doesn't put an app with hidden windows to sleep.
func pagesGoing(bool) {}

// hideWhileGoing: a Windows app's windows go at once as it ends; its pages
// go on writing down what they hold all the same.
const hideWhileGoing = true

// storageSettle: WebView2 keeps what a page wrote as its process ends.
const storageSettle time.Duration = 0
