//go:build linux && !android

package main

import (
	"os"
	"sync/atomic"
)

// On Linux the desktop lets an app bring its window in front by a token it
// gives with the person's press: a second start of the app gets one in its
// environment and hands it to the app running (links_desktop.go), whose
// window shows itself with it (showAppWindow).

// frontTokens are the environment's names for the token.
var frontTokens = []string{"XDG_ACTIVATION_TOKEN", "DESKTOP_STARTUP_ID"}

// frontTokenData is what a second start calls the token it hands over.
const frontTokenData = "front-token"

// frontTokenKept is the token a second start handed over, for the window's
// next showing.
var frontTokenKept atomic.Pointer[string]

// startFrontToken is the token this start was given, "" for none.
func startFrontToken() string {
	for _, name := range frontTokens {
		if token := os.Getenv(name); token != "" {
			return token
		}
	}
	return ""
}

// secondStartData is what this start hands the app running, should it be a
// second one: its token.
func secondStartData() map[string]string {
	return map[string]string{frontTokenData: startFrontToken()}
}

// keepFrontToken keeps the token a second start handed over.
func keepFrontToken(data map[string]string) {
	if token := data[frontTokenData]; token != "" {
		frontTokenKept.Store(&token)
	}
}

// letTakeFront, passFrontToRunningApp: the token goes with the request
// (singleInstance).
func letTakeFront(int) {}

func passFrontToRunningApp(string) {}

// dropFrontToken lets go of this start's token once its window has it: the
// programs the app starts would take it for theirs.
func dropFrontToken() {
	for _, name := range frontTokens {
		_ = os.Unsetenv(name)
	}
}

// letBrowserTakeFront: the browser comes in front by the token openAddress
// gives it.
func letBrowserTakeFront() {}

// bringAppForward: a window's Focus brings it forward.
func bringAppForward() {}
