//go:build ios || android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// markedPage: a phone's app keeps no mark for its computer
// (browser_open_desktop.go).
func markedPage(_, address string) string { return address }

// linkOpensOnWeb: a phone's window opens the links it is handed itself
// (links_on_web_desktop.go).
func linkOpensOnWeb(string) bool { return false }

// pagesAtLaunchHides: a phone's window opens on its pages (pages_at_launch.go).
func pagesAtLaunchHides(bool) bool { return false }

// askPagesAtLaunch: see pagesAtLaunchHides.
func askPagesAtLaunch(*application.WebviewWindow) {}

// pagesOpenAtLaunch: a phone's app opens no pages on the web as it starts
// (pages_at_launch.go).
func pagesOpenAtLaunch() bool { return false }
