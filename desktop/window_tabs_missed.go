//go:build (darwin && !ios) || windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A tab's page whose web view didn't start (webview_start_windows.go) is
// made again a moment later, shown if its tab is then the one in front;
// till then the tab stands in its strip over an empty page, and showing it
// makes none at once. The page started ahead is made again later still: it
// waits for a quiet moment anyway, and on a computer too busy to start one
// it would only hold the window's thread again.
const (
	tabViewRetryWait  = 3 * time.Second
	spareTabRetryWait = time.Minute
)

// tabViewsHeld are the tabs whose page is made again later, with when.
var tabViewsHeld = map[*appTab]time.Time{}

// newTabWindow makes a tab's window, or nil where its web view didn't
// start, or didn't a moment ago, or waits for typing to rest
// (window_tabs_views_ahead.go).
func (t *windowTabs) newTabWindow(frame *tabFrame, tab *appTab) *application.WebviewWindow {
	if until, held := tabViewsHeld[tab]; held && time.Now().Before(until) || tabViewTyped(tab) {
		return nil
	}
	delete(tabViewsHeld, tab)
	window := newTabViewWindow(tabWindowOptions(tab.path))
	if window == nil {
		t.tabViewMissed(frame, tab)
	}
	return window
}

// tabViewMissed takes a tab whose page's web view didn't start.
func (t *windowTabs) tabViewMissed(frame *tabFrame, tab *appTab) {
	if tab == t.spare {
		t.spare, t.spareReady, t.spareDrawn = nil, false, false
		if !t.sparePlanned {
			t.sparePlanned = true
			time.AfterFunc(spareTabRetryWait, func() { onMain(t.makeSpare) })
		}
		return
	}
	tabViewsHeld[tab] = time.Now().Add(tabViewRetryWait)
	time.AfterFunc(tabViewRetryWait, func() {
		onMain(func() {
			delete(tabViewsHeld, tab)
			if t.quitting || tabsQuitting.Load() || tab.window != nil || !containsFrame(t.frames, frame) || frame.index(tab) < 0 {
				return
			}
			if window := t.tabWindow(frame, tab); window != nil && frame.active == tab {
				t.showChosen(frame, !frame.keysOnStrip)
				titleWindow(frame)
			}
		})
	})
}
