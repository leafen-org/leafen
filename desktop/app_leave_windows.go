//go:build windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/events"
)

// pageLoadedEvent is the app window's web view having loaded a page (app_leave.go).
var pageLoadedEvent = events.Windows.WebViewNavigationCompleted

// computerEnding: Windows ends the app with the computer by its own message,
// not by asking it to end.
func computerEnding() bool { return false }

// pagesGoing: Windows doesn't put an app with hidden windows to sleep.
func pagesGoing(bool) {}

// hideWhileGoing: a Windows app's window goes at once as it ends; its page
// goes on writing down what it holds all the same.
const hideWhileGoing = true

// storageSettle: WebView2 keeps what a page wrote as its process ends.
const storageSettle time.Duration = 0
