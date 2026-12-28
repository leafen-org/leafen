//go:build (darwin && !ios) || windows || (linux && !android)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// windowServices are what only a computer's window calls: the background it
// keeps serving in, the network proxy setting, what opens its new windows
// (new_window.go), its title bar (service_window.go), the command search's
// window (quick_search_desktop.go) and a page holding changes to send
// (page_sending_desktop.go).
func windowServices() []application.Service {
	return append(pageServices(), []application.Service{
		application.NewService(desktopBackground),
		application.NewService(desktopNetworkProxy),
		application.NewService(&WindowOpener{}),
		application.NewService(serviceBar),
		application.NewService(&Tabs{}),
		application.NewService(&QuickSearch{}),
		application.NewService(&PageSending{}),
		application.NewService(newAppLogins()),
	}...)
}

// desktopBackground keeps the app running while this computer serves
// (background_desktop.go).
var desktopBackground = &Background{}

// desktopNetworkProxy is the proxy setting the window changes.
var desktopNetworkProxy = &NetworkProxy{}

// startBackground gives the background its window and server, and takes
// away what an earlier version kept for pages outside the window
// (pages_at_launch.go).
func startBackground(desktop *application.App, window *application.WebviewWindow, local *localServer, hidden func() bool) {
	desktopBackground.start(desktop, window, local, hidden)
	followWindowPage(window)
	go retireEarlierWindowKeeping()
}
