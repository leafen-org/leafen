//go:build android

package main

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Android's status and navigation bars take the screen's edges (Bars), not
// the window's color.
func setSystemBars(application.RGBA, bool) {}

// setBarEdges gives the status bar the screen's top color and the navigation
// bar its bottom one, with light icons on a dark page and dark ones on a
// light page (LeafenSystemBars.java).
func setBarEdges(top, bottom application.RGBA, dark bool) {
	style := "dark"
	if dark {
		style = "light"
	}
	application.Android.SetStatusBar(fmt.Sprintf(`{"style":%q,"status":"#%02x%02x%02x","navigation":"#%02x%02x%02x"}`,
		style, top.Red, top.Green, top.Blue, bottom.Red, bottom.Green, bottom.Blue))
}

// The window's own launch ground stands until the page draws.
func launchWindowBackground() application.RGBA { return application.RGBA{} }
