//go:build windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// A start of the app that hands its request to the app already running on
// the same data — a second start from a shortcut, the Start menu or a
// leafen: link — lets that app bring its window in front, and the app
// starting itself again as it ends (startAgainIfAsked) lets that start:
// Windows lets a program take the front only while it may (the person's
// last press was in it, or the program in front started it), and a
// program that may can let another. The running app's window stayed behind
// the window in front, its taskbar button lit, as a second start from the
// Run box with File Explorer in front handed it its request (the Windows
// VM, 2026-12-08, 2 of 2); a request the app ending took so started it
// again with its windows behind (seen once). Electron's second start lets
// its running app come in front so (Chromium's process finder calls
// AllowSetForegroundWindow before it sends the request).

var procAllowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// letTakeFront lets a process bring its window in front, as this one may.
func letTakeFront(pid int) {
	if pid > 0 {
		procAllowSetForegroundWindow.Call(uintptr(pid))
	}
}

// passFrontToRunningApp lets the app already running under the single
// instance id bring its window in front: the app whose message window
// Wails hands this start's request to (its windowsLock, by these names).
func passFrontToRunningApp(id string) {
	name := "wails-app-" + id
	hwnd := w32.FindWindowW(windows.StringToUTF16Ptr(name+"-sic"), windows.StringToUTF16Ptr(name+"-siw"))
	if hwnd == 0 {
		return
	}
	_, pid := w32.GetWindowThreadProcessId(hwnd)
	letTakeFront(pid)
}

// asfwAny lets every process bring its window in front (ASFW_ANY).
const asfwAny = ^uint32(0)

// letBrowserTakeFront lets the browser the app opens a page in come in front,
// as this app may: its window stays behind for a page it hands the browser
// (links.go), so the browser takes the front the person's leafen: link gave
// this app, and not only its taskbar button.
func letBrowserTakeFront() {
	procAllowSetForegroundWindow.Call(uintptr(asfwAny))
}
