//go:build ios || android

package main

// markedPage: a phone's app keeps no mark for its computer
// (browser_open_desktop.go).
func markedPage(_, address string) string { return address }

// linkOpensOnWeb: a phone's window opens the links it is handed itself
// (links_on_web_desktop.go).
func linkOpensOnWeb(string) bool { return false }

// openPagesAtLaunch: a phone's window opens on its pages (pages_at_launch.go).
func openPagesAtLaunch(bool) {}
