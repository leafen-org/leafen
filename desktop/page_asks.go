//go:build (linux && !android) || windows

package main

// What a page in the app's windows asks to use is answered by one rule, here,
// on Linux (page_asks_linux.go) and Windows (page_asks_windows.go) alike, as a
// browser and the app on a Mac answer it: a server the person connected —
// another organization's too — and an app the server installed are not the
// app's to give the camera, the microphone, the clipboard or the device's
// location.

// What a page asks for.
const (
	pageAskCapture   = iota // the camera, the microphone or the screen
	pageAskClipboard        // reading the clipboard, past the paste keys
	pageAskLocation
	// What else the web view asks, which it answers its own way.
	pageAskOther
)

// How the app answers it.
const (
	pageAskRefused = iota
	pageAskGiven
	// The person answers a question over the window naming the page's site.
	pageAskPerson
	// The person's own Paste beside the press that asked gives it.
	pageAskPaste
)

// pageAskAnswer is the app's answer to what a page at an address asks for.
func pageAskAnswer(asks int, address string) int {
	switch asks {
	case pageAskCapture:
		return pageAskPerson
	case pageAskClipboard:
		return pageAskPaste
	case pageAskLocation:
		// The app's own page alone, which the desktop then gives or not.
		if ownPageAddress(address) {
			return pageAskGiven
		}
	}
	return pageAskRefused
}
