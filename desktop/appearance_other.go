//go:build !ios && !android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// A computer has no status bar of the app's; its window's title bar follows
// the page's theme (service_window.go setSystemBars).
func setBarEdges(application.RGBA, application.RGBA, bool) {}

// The window's own launch ground stands until the page draws.
func launchWindowBackground() application.RGBA { return application.RGBA{} }
