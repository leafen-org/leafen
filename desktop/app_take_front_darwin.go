//go:build darwin && !ios

package main

// letTakeFront, passFrontToRunningApp: a Mac app brought forward — a second
// start of it, or its start again as it ends — comes in front itself
// (app_take_front_windows.go).
func letTakeFront(int) {}

func passFrontToRunningApp(string) {}

// letBrowserTakeFront: a Mac's browser comes in front as the app opens a page in it.
func letBrowserTakeFront() {}
