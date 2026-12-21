//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// singleInstance keeps one app running for its data: starting it again —
// as the system does on Windows to open a leafen: link — hands the new
// start's link to the running app (links.go), or, started without one,
// brings its window forward. A development build pointed at other data, or a
// test, is its own app.
func singleInstance() *application.SingleInstanceOptions {
	id := signInReturnScheme
	if dir := otherDataFolder(); dir != "" {
		digest := sha256.Sum256([]byte(dir))
		id += ".dev-" + hex.EncodeToString(digest[:6])
	}
	// A start that hands its request to the app running lets it come in
	// front (app_take_front_windows.go).
	passFrontToRunningApp(id)
	return &application.SingleInstanceOptions{
		UniqueID:       id,
		AdditionalData: secondStartData(),
		OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
			keepFrontToken(data.AdditionalData)
			// Started again as it ends, it starts again once it has ended,
			// with that start's link (app_start_again.go).
			if len(data.Args) > 0 && startAgainOnceEnded(data.Args[1:]) {
				return
			}
			opened := false
			for _, arg := range data.Args {
				if strings.Contains(arg, "://") {
					links.opened(arg)
					opened = true
				}
			}
			if window := links.window; !opened && window != nil {
				showAppWindow(window)
			}
		},
	}
}

// showWindowForLink brings the app's window forward, the app in front of the
// one in use: the link was opened in another app, or by a command in a
// terminal.
func showWindowForLink(window *application.WebviewWindow) {
	onMain(func() {
		showAppWindow(window)
		bringAppForward()
	})
}
