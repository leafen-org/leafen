//go:build windows

package main

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// What this system does its own way for the window's tabs (window_tabs.go).
// Every one is called on the main thread but tabMemory, computerMemory,
// watchMemoryShort, showTabMenu and askOverWindow, which wait for it
// themselves.
//
// The window is, from its top: the row of tabs, as tall as the title bar it
// is drawn in the place of, up to the window's three buttons, which stay the
// app's own (service_window_windows_frame.go); under it the tab shown, over
// the window's own page. Each web view but that page is one of the app's own
// making, in a window of its own (window_tabs_windows_view.go,
// window_tabs_windows_pane.go). In full screen there is no row and the page
// takes the whole screen, as a browser's does.

// windowHasTabs says whether the window has tabs here yet.
const windowHasTabs = true

// ownPageOrigin is where the app's own pages are.
const ownPageOrigin = "http://wails.localhost"

// tabShown is the tab the window shows, "" for its own page.
var tabShown string

// shownTabView is the web view of the tab shown, nil where it is the
// window's own page, or the window's ground alone: the tab's web view isn't
// there yet, or its page is on its way out and another tab is shown next.
func shownTabView() *tabView {
	if view := tabViews[tabShown]; view != nil && !view.leaving {
		return view
	}
	return nil
}

// dressTabWindowAgain is how soon the row is made again where it couldn't
// be: before the window's own page has its browser to share, and after that
// browser ended, till Wails has started it again.
const dressTabWindowAgain = 25 * time.Millisecond

// dressTabWindow lays the app's window out for its tabs: the row's web view
// in the place of the title bar, beside the window's own buttons, the
// window's own page under it. The room for the row is there from the window's
// first (takeTitleBarAtCreate).
func dressTabWindow(window *application.WebviewWindow) {
	if tabViews[tabRow] != nil {
		return
	}
	if newTabView(window, tabRowOpening()) != nil {
		dressTabWindowSoon(window)
		return
	}
	keepPageEdges(window)
	layTabs(window, false)
}

func dressTabWindowSoon(window *application.WebviewWindow) {
	time.AfterFunc(dressTabWindowAgain, func() { onMain(func() { dressTabWindow(window) }) })
}

// tabsRoom: the row's web view ends before the window's buttons.
func tabsRoom(*application.WebviewWindow) TabsRoom { return TabsRoom{Buttons: "end"} }

// makeTabView makes a tab's web view, hidden, under the row, and has it load
// its address; the row's own too, made again as soon as it can be.
func makeTabView(window *application.WebviewWindow, opening tabOpening) error {
	if opening.id == tabRow {
		dressTabWindow(window)
		return nil
	}
	if err := newTabView(window, opening); err != nil {
		return err
	}
	layTabs(window, false)
	go onMain(func() { restTabs(window) })
	return nil
}

// showTabView shows a tab's web view over the others, with the keys; "" shows
// the window's own page, and a tab with no web view yet the window's ground.
// The page shown comes first, and has the keys before the one left goes out
// of sight; what of the rest waits on WebView2 is done once the window has
// shown it (restTabs).
func showTabView(window *application.WebviewWindow, id string) {
	tabShown = id
	layTabs(window, true)
	go onMain(func() { restTabs(window) })
}

// removeTabView lets go of a tab's web view.
func removeTabView(_ *application.WebviewWindow, id string) {
	if view := tabViews[id]; view != nil {
		view.end()
	}
}

// tabViewGo has a tab's web view go to an address.
func tabViewGo(_ *application.WebviewWindow, id, address string) {
	if view := tabViews[id]; view != nil {
		view.when(func() { view.goTo(address) })
	}
}

// tabViewRun runs a script in a tab's page, in the page's own world.
func tabViewRun(_ *application.WebviewWindow, id, script string) {
	if view := tabViews[id]; view != nil {
		view.when(func() { view.run(script) })
	}
}

// tabViewLeaves has a tab's page keep a shown one's pace while it goes and
// writes down what it holds, though its window is out of sight: WebView2
// slows a hidden page's timers to one a second, and to one a minute in time.
func tabViewLeaves(_ *application.WebviewWindow, id string) {
	if view := tabViews[id]; view != nil {
		view.leaving = true
		layTabs(view.window, false)
		view.tell(true)
		view.keepLittle(false)
	}
}

// endTabComposing ends text still being composed in a tab as it stands; ""
// for the page shown, the window's own too. The page ends it itself
// (composingEnds): WebView2 drops the syllable being composed where the app
// takes the keys from it, though it keeps it as a person's press does.
func endTabComposing(window *application.WebviewWindow, id string) {
	if view := tabViews[id]; view != nil {
		view.when(func() { view.run(composingEnds) })
	} else if id == "" {
		runInShownPage(window, composingEnds)
	}
}

// focusShownPage gives the keys to the page the window shows — the row where
// it shows none yet —, while the window is the one in front.
func focusShownPage(window *application.WebviewWindow) {
	if hwnd := hwndOf(window); hwnd == 0 || w32.GetForegroundWindow() != hwnd {
		return
	}
	if shown := shownTabView(); shown != nil {
		shown.focus()
	} else if own := controllerOf(window); own != nil && tabShown == "" {
		own.call(controllerMoveFocus, moveFocusProgrammatic)
	} else if row := tabViews[tabRow]; row != nil {
		row.focus()
	}
}

// tabMemory is what each tab's page's process uses, in bytes, by the tab's
// id; a process several share is divided between them, and one not known is
// left out.
func tabMemory(window *application.WebviewWindow) map[string]uint64 { return readTabMemory(window) }
