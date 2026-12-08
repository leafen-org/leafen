//go:build (darwin && !ios) || windows

package main

import "time"

// The command search window made ahead as the app starts (quick_search_desktop.go)
// waits for the app's first screen and for the person's input to rest, as the
// page a new tab takes does (window_tabs_spare.go): making a web view holds the
// window's thread, and what is pressed or typed meanwhile waits. Made the moment
// the app started, on the Windows VM its making held the thread from about 0.2 s
// to 0.9–2.1 s, the first tab's page made only after it (2026-12-07); made after
// the first screen, the first tab's page is made first. Asked for before then,
// it is made at once, as it always was.

// quickSearchAheadWait is how long after the start, and after each look that
// found the app still starting or the person busy, it looks again.
const quickSearchAheadWait = 3 * time.Second

// followCommandSearchOnceStarted has the window follow command search, as
// `on` says when it does, once input rested and, when the app starts with a
// window (`screen`), once that window's tab has drawn its first screen — at
// most a minute on, as a tab's start (tabStartAtMost).
func followCommandSearchOnceStarted(on func() bool, screen bool) {
	since := time.Now()
	var look func()
	look = func() {
		time.AfterFunc(quickSearchAheadWait, func() {
			onMain(func() {
				if tabsQuitting.Load() {
					return
				}
				_, front := desktopTabs.front()
				starting := front == nil || front.window == nil || (front.starting == front.window && !front.startDrawn)
				waitsScreen := screen && starting && time.Since(since) < tabStartAtMost
				if waitsScreen || !inputRested(spareInputRest) || behindWaiting() {
					look()
					return
				}
				go followCommandSearch(on())
			})
		})
	}
	look()
}

// commandSearchOn says whether command search is on now.
func (background *Background) commandSearchOn() bool {
	background.mu.Lock()
	defer background.mu.Unlock()
	return background.settings.CommandSearch
}
