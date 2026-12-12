//go:build (darwin && !ios) || windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// windowServices are what only a computer's window calls: the background it
// keeps serving in, the network proxy setting, what opens its new windows
// (new_window.go), the command search's window (quick_search_desktop.go), a
// page holding changes to send (page_sending_desktop.go), and the first
// start's hand-over of the tabs an earlier version kept to the browser
// (browser_handoff.go).
func windowServices() []application.Service {
	return []application.Service{
		application.NewService(desktopBackground),
		application.NewService(desktopNetworkProxy),
		application.NewService(&WindowOpener{}),
		application.NewService(&QuickSearch{}),
		application.NewService(&PageSending{}),
		application.NewService(browserHandoffAtStart()),
	}
}

// desktopBackground keeps the app running while this computer serves
// (background_desktop.go).
var desktopBackground = &Background{}

// desktopNetworkProxy is the proxy setting the window changes.
var desktopNetworkProxy = &NetworkProxy{}

// startBackground gives the background its window and server.
func startBackground(desktop *application.App, window *application.WebviewWindow, local *localServer, hidden func() bool) {
	desktopBackground.start(desktop, window, local, hidden)
}
