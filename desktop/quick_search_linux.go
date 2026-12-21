//go:build linux && !android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// The Linux app's command search window shows and hides as any window does,
// its page opening its search as the window comes up.

// searchHeldWhileAway: no — the page closes its search as the window goes
// away and opens it as the window comes up.
const searchHeldWhileAway = false

// makeQuickSearchWindow makes the window, hidden.
func makeQuickSearchWindow(options application.WebviewWindowOptions) *application.WebviewWindow {
	return application.Get().Window.NewWithOptions(options)
}

func showQuickSearchWindow(window *application.WebviewWindow) {
	window.Show()
	window.Focus()
}

func hideQuickSearchWindow(window *application.WebviewWindow) { window.Hide() }

// keepPageRunning: WebKitGTK runs a hidden window's page.
func keepPageRunning(*application.WebviewWindow) {}
