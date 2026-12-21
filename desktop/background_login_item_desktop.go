//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Opening at login is the system's login item (background_darwin.go,
// background_windows.go), whose state the system takes its time to say —
// macOS 0.7–1.1 s each time (2026-12-13). Every search the app opens asks
// for the state (State), its foot showing the command search's key, and so
// do the settings; so the
// state is asked behind — as the app starts, at each step that keeps opening
// at login in step with serving, after each change of it and as the window
// comes forward, back from the system's settings where the person may have
// approved it or turned it off — and State answers what the system said
// last, at once.

// followLoginItem asks for the state as the app starts, and again each time
// the window comes forward (one ask at a time).
func (background *Background) followLoginItem(window *application.WebviewWindow) {
	go background.askLoginItem()
	window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		if !background.loginItemAsking.CompareAndSwap(false, true) {
			return
		}
		go func() {
			defer background.loginItemAsking.Store(false)
			background.askLoginItem()
		}()
	})
}

// followServing keeps opening at login as its switch says — "while this
// computer serves its workspace to other devices, Leafen opens when you log
// in": on while it serves, off once it stops (the outside address turned off,
// "나중에" after choosing Tailscale at the first run), on again when it serves
// again. Only on a known answer, so a start before the server is up keeps
// what the last run left. A Mac's item still waiting for approval goes too;
// Windows' startup app the person turned off ("needs-approval" there) is
// theirs to turn on and is left as it is.
func (background *Background) followServing(serving bool) {
	state := background.askLoginItem()
	switch {
	case serving && state == "off":
		background.setLoginItem(true)
	case !serving && (state == "on" || state == "needs-approval" && runtime.GOOS == "darwin"):
		background.setLoginItem(false)
	}
}

// askLoginItem asks the system for the login item's state, outside mu, and
// keeps it for State.
func (background *Background) askLoginItem() string {
	background.loginItemMu.Lock()
	defer background.loginItemMu.Unlock()
	state := loginItemState()
	background.mu.Lock()
	background.loginItem = state
	background.mu.Unlock()
	return state
}

// setLoginItem turns opening at login on or off, keeping the state the
// system says after.
func (background *Background) setLoginItem(on bool) {
	_ = setLoginItem(on)
	background.askLoginItem()
}

// knownLoginItem is the login item's state as the system last said it;
// before it first has, what it says to the ask made as the app started
// (waited for, not asked again).
func (background *Background) knownLoginItem() string {
	if state := background.lastLoginItem(); state != "" {
		return state
	}
	background.loginItemMu.Lock()
	state := background.lastLoginItem()
	background.loginItemMu.Unlock()
	if state != "" {
		return state
	}
	return background.askLoginItem()
}

func (background *Background) lastLoginItem() string {
	background.mu.Lock()
	defer background.mu.Unlock()
	return background.loginItem
}
