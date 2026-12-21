//go:build (darwin && !ios) || windows

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// allTabsGap is how far under the row's button the window of every tab opens.
const allTabsGap = 4

// showAllTabsWindow shows the window of every tab under the row's button,
// whose end and foot these are in the app's window, with the keys; on the
// main thread.
func showAllTabsWindow(window, made *application.WebviewWindow, end, foot float64) {
	x, y := window.Position()
	made.SetPosition(x+int(end)-allTabsWidth, y+int(foot)+allTabsGap)
	made.Show()
	made.Focus()
}

// hideAllTabsWindow takes it out of sight; on the main thread.
func hideAllTabsWindow(made *application.WebviewWindow) { made.Hide() }
