//go:build windows

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// A window's keys are handed once as it comes in front — by the app, where
// they go (frameFocused): its shown page, the strip's menu left open, or
// the part of the strip that held them.
//
// Wails hands its own web view — a frame's is the strip — the keys as the
// window is activated, again as the window itself takes the focus, and once
// more on Focus: each a WebView2 MoveFocus that waits on the browser while
// the app's thread does nothing else; the app then moved them on to the
// page. Brought forward from the tray (command search off), the window's
// Focus held the app's thread 0.6 s and the keys' way to the page 0.2 s
// more, and a press that brought a window in front held it 0.05–0.5 s as
// the window was activated (the Windows VM, 2026-12-07). Wails leaves a
// disabled window's web view alone, so the frame reads as disabled while
// Wails answers its activation and its focus, and is brought forward
// without Wails' Focus: from the tray 0.02–0.05 s and 0.02–0.04 s, for a
// press 0.03–0.09 s; a letter typed 30 ms after still reaches the page.

// withoutWailsKeys runs Wails' answer to a frame's activation or focus with
// the frame reading as disabled: its style alone — EnableWindow, disabling
// it, would send it WM_CANCELMODE, which ends a mouse capture, in the
// middle of the press that activates it.
func withoutWailsKeys(hwnd w32.HWND, next func() uintptr) uintptr {
	style := uint32(w32.GetWindowLong(hwnd, w32.GWL_STYLE))
	if style&w32.WS_DISABLED != 0 {
		return next()
	}
	w32.SetWindowLong(hwnd, w32.GWL_STYLE, style|w32.WS_DISABLED)
	defer w32.SetWindowLong(hwnd, w32.GWL_STYLE, uint32(w32.GetWindowLong(hwnd, w32.GWL_STYLE))&^w32.WS_DISABLED)
	return next()
}

// raiseFrame brings a frame in front, restored if it was minimized; its keys
// are the app's to hand (focusFrame).
func raiseFrame(window *application.WebviewWindow) {
	hwnd := hwndOf(window)
	if hwnd == 0 {
		window.Focus()
		return
	}
	window.UnMinimise()
	w32.SetForegroundWindow(hwnd)
}
