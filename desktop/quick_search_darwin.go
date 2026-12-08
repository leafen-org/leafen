//go:build darwin && !ios

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// The Mac app's command search window shows and hides as any window does:
// its page, kept running while hidden (keepPageRunning), opens its search as
// the window comes up and draws it within a frame (18 ms, 2026-12-07).

// searchHeldWhileAway: no — the page closes its search as the window goes
// away and opens it as the window comes up.
const searchHeldWhileAway = false

// makeQuickSearchWindow makes the window, hidden: a panel that takes no keys
// till it is shown (quickSearchOptions).
func makeQuickSearchWindow(options application.WebviewWindowOptions) *application.WebviewWindow {
	return application.Get().Window.NewWithOptions(options)
}

func showQuickSearchWindow(window *application.WebviewWindow) {
	window.Show()
	window.Focus()
}

func hideQuickSearchWindow(window *application.WebviewWindow) { window.Hide() }
