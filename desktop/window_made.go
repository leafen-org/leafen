package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The app's window is made a moment after the app has started: Wails keeps
// the window, then has the main thread make it, and what the app was started
// for — a link, a second start handing it one, the tray's Open — may come to
// the main thread between the two. Of a window not made yet Wails shows
// nothing, or ends the app (v3.1.0: windowsWebviewWindow.focus, its web view
// not there): an app started by a link right after it had ended said that
// Leafen's window couldn't be opened, about every third time on a busy
// computer. So what the app does with its window waits for it to be made.

// windowMadeAgain is how soon it is looked again whether the window is made.
const windowMadeAgain = 10 * time.Millisecond

// onceMade does something with an app window on the main thread once it is
// made: at once where it is.
func onceMade(window *application.WebviewWindow, do func()) {
	application.InvokeSync(func() {
		if window.NativeWindow() != nil {
			do()
			return
		}
		time.AfterFunc(windowMadeAgain, func() { onceMade(window, do) })
	})
}
