//go:build darwin && !ios

package main

// letTakeFront, passFrontToRunningApp: a Mac app brought forward — a second
// start of it, or its start again as it ends — comes in front itself
// (window_tabs_take_front_windows.go).
func letTakeFront(int) {}

func passFrontToRunningApp(string) {}
