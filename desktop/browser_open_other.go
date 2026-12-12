//go:build !((darwin && !ios) || windows)

package main

// markedPage: a phone's app keeps no mark for its computer
// (browser_open_desktop.go).
func markedPage(_, address string) string { return address }
