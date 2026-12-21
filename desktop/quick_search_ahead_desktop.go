//go:build (darwin && !ios) || windows || (linux && !android)

package main

import "time"

// The command search window made ahead as the app starts (quick_search_desktop.go)
// waits a moment: making a web view holds the window's thread, and the
// app's own window and its first screen come first. Asked for before then,
// it is made at once.

// quickSearchAheadWait is how long after the start it is made.
const quickSearchAheadWait = 3 * time.Second

// followCommandSearchOnceStarted has the window follow command search, as
// `on` says when it does, a moment after the app starts.
func followCommandSearchOnceStarted(on func() bool, _ bool) {
	time.AfterFunc(quickSearchAheadWait, func() {
		if !appEnding() {
			followCommandSearch(on())
		}
	})
}

// commandSearchOn says whether command search is on now.
func (background *Background) commandSearchOn() bool {
	background.mu.Lock()
	defer background.mu.Unlock()
	return background.settings.CommandSearch
}
