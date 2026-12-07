//go:build !ios && !android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Elsewhere the system draws the status bar, if any.
func setSystemBars(application.RGBA, bool) {}

func setBarEdges(application.RGBA, application.RGBA, bool) {}

// The window's own launch ground stands until the page draws.
func launchWindowBackground() application.RGBA { return application.RGBA{} }
