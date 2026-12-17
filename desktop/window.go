package main

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The app's window opens at this size in the middle of the screen, or as
// large as the screen's work area where that is smaller (window_on_screen.go).
const windowWidth, windowHeight = 1320, 860

// The window shrinks no further than this (640×480 on the Mac and Windows
// alike). Without one a Mac window went down to 87×33, its three lights
// alone, and hard to take hold of again at a screen's edge.
const windowMinWidth, windowMinHeight = 640, 480

// appWindowAsked says the app's window was asked forward — the Dock, the
// menu bar's or tray's icon, a link, a second start — which a start behind
// its window then leaves as the person left it (background_desktop.go).
var appWindowAsked atomic.Bool

// showAppWindow brings the app's window forward, as asked; one brought back
// from out of sight fits its screen first, which may have changed meanwhile
// (window_on_screen.go).
func showAppWindow(window *application.WebviewWindow) {
	appWindowAsked.Store(true)
	if !window.IsVisible() {
		fitOnScreen(window)
	}
	window.Show()
	window.Focus()
}

// windowsPagePermissions are what a page in an app window may use on
// Windows without asking: everything WebView2 asks about, but the
// microphone and the camera, which it asks for as a browser does — a
// service's page the window goes to (the messenger's clips and calls) is
// the server's, not the app's. The Mac's WebKit asks for those two alone too.
// The kinds past the clipboard are WebView2's by number: several downloads
// at once, reading and writing files, playing sound unasked, the computer's
// fonts, MIDI's system messages and placing windows on the screens.
var windowsPagePermissions = map[application.CoreWebView2PermissionKind]application.CoreWebView2PermissionState{
	application.CoreWebView2PermissionKindMicrophone:    application.CoreWebView2PermissionStateDefault,
	application.CoreWebView2PermissionKindCamera:        application.CoreWebView2PermissionStateDefault,
	application.CoreWebView2PermissionKindGeolocation:   application.CoreWebView2PermissionStateAllow,
	application.CoreWebView2PermissionKindNotifications: application.CoreWebView2PermissionStateAllow,
	application.CoreWebView2PermissionKindOtherSensors:  application.CoreWebView2PermissionStateAllow,
	application.CoreWebView2PermissionKindClipboardRead: application.CoreWebView2PermissionStateAllow,
	7:  application.CoreWebView2PermissionStateAllow,
	8:  application.CoreWebView2PermissionStateAllow,
	9:  application.CoreWebView2PermissionStateAllow,
	10: application.CoreWebView2PermissionStateAllow,
	11: application.CoreWebView2PermissionStateAllow,
	12: application.CoreWebView2PermissionStateAllow,
}

// appWindowOptions are an app window's, opening on the page at path: the
// first window's, and each one a page asks to open in a new window
// (new_window.go).
func appWindowOptions(path string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:            "Leafen",
		Width:            windowWidth,
		Height:           windowHeight,
		MinWidth:         windowMinWidth,
		MinHeight:        windowMinHeight,
		URL:              path,
		BackgroundColour: lastWindowBackground(),
		// A video's own full-screen control, as in a browser: WebKit leaves it out
		// unless the page may go full screen (the player had none).
		Windows: application.WindowsWindow{Permissions: windowsPagePermissions},
		Mac: application.MacWindow{
			WebviewPreferences: application.MacWebviewPreferences{
				FullscreenEnabled: application.Enabled,
				// Tab goes to every button, box and link, as in Chrome, and ⌥Tab
				// to text fields alone: WebKit's own default, under the system's
				// keyboard navigation turned off, gives Tab to text fields only
				// (a screen of buttons took no Tab at all).
				TabFocusesLinks:             application.Enabled,
				ApplicationNameForUserAgent: safariUserAgentName(),
				// A video site's player starts after its press has passed, which a
				// WebKit view holding media for a gesture refuses: YouTube stayed on
				// its picture. A browser lets a page play once used.
				EnableAutoplayWithoutUserAction: application.Enabled,
			},
		},
	}
}
