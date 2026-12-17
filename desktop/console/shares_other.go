//go:build !windows

package main

// onThisConsole: elsewhere a program has its terminal from its start.
func onThisConsole(int) bool { return true }
