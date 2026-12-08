//go:build (darwin && !ios) || windows

package main

import (
	"net/url"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A new tab's page is one the app started ahead, as Notion's app opens a new
// tab on its prewarmed one (7.44.1's tab manager, read 2026-12-06: once a
// tab is ready it starts a tab at its /blank page in the account in front,
// keeps it behind the shown tab, and a new tab takes it and goes to its page
// in place while the next one is made). The app keeps one page started at
// home behind the window in front, in the sign-in its shown tab shows (the
// spare); a new tab in that sign-in takes it, its page going to the tab's
// page in place (web/src/lib/desktopTabs.ts), and shows it once drawn there
// (showChosen). Started afresh, a new tab's page came 1.2–1.5 s after the
// press on a Mac and about 3 s on the Windows VM (2026-12-05), nearly all of
// it the app starting in the new web view.

const (
	// spareTabPath is where the spare page starts: home, as the command
	// search window's page starts (quick_search_desktop.go).
	spareTabPath = "/home"
	// spareTabGoEvent gives the spare page the page to go to.
	spareTabGoEvent = "leafen:tab-go"
	// spareTabWait is how long after a tab's page has drawn, or the spare
	// was taken, the next spare is made: not while the page just opened
	// starts or is first typed in.
	spareTabWait = 3 * time.Second
)

// planSpare makes the spare page a moment from now, unless there is one.
func (t *windowTabs) planSpare() {
	if t.spare != nil || t.sparePlanned || t.quitting || tabsQuitting.Load() {
		return
	}
	t.sparePlanned = true
	time.AfterFunc(spareTabWait, func() { onMain(t.makeSpare) })
}

// makeSpare starts the spare page behind the window in front, in the
// sign-in its shown tab shows: once that tab's page has drawn, signed in,
// and the pages of tabs opened behind are made (window_tabs_views_ahead.go).
func (t *windowTabs) makeSpare() {
	t.sparePlanned = false
	if t.spare != nil || t.quitting || tabsQuitting.Load() {
		return
	}
	frame, front := t.front()
	if frame == nil || !frame.adopted || front == nil || front.window == nil || front.signIn == "" {
		return
	}
	if (front.starting == front.window && !front.startDrawn) || !inputRested(spareInputRest) || behindWaiting() {
		t.planSpare()
		return
	}
	spare := &appTab{id: "spare", path: spareTabPath, back: -1, signIn: front.signIn, unusedSince: time.Now()}
	t.spare, t.spareReady, t.spareDrawn = spare, false, false
	t.tabWindow(frame, spare)
}

// spareFollows takes a tab's page telling a sign-in of its own: the shown
// tab's in front has the spare page made in it — one made before in
// another (an account first told without its user) goes.
func (t *windowTabs) spareFollows(frame *tabFrame, tab *appTab) {
	if tab.signIn == "" {
		return
	}
	if front, shown := t.front(); front != frame || shown != tab {
		return
	}
	if spare := t.spare; spare != nil && spare.signIn != tab.signIn {
		t.dropSpare()
	}
	t.planSpare()
}

// spareOf says whether a window is the spare page's.
func (t *windowTabs) spareOf(window application.Window) *appTab {
	if spare := t.spare; spare != nil && spare.window != nil && window != nil && spare.window.ID() == window.ID() {
		return spare
	}
	return nil
}

// spareSaid takes what the spare page tells: only that its first screen is
// drawn, which ends its start, and whether that is the app signed in — its
// search for a new tab ready — which a new tab may take. A page on another
// screen (the start's recovery while its server was held, signing in) is
// none: it stayed there once the server answered, and a new tab took it
// (seen 2026-12-06); the shown tab back in the app has another made
// (spareCheck).
func (t *windowTabs) spareSaid(spare *appTab, report tabReport) {
	if report.Drawn {
		t.spareDrawn = true
		t.drawn(spare)
	}
	t.spareReady = report.Drawn && report.Search
}

// spareCheck takes the shown tab's page in front telling it is the app
// signed in: a spare page is made if none is, and one drawn on another
// screen is made again.
func (t *windowTabs) spareCheck(frame *tabFrame, tab *appTab) {
	if front, shown := t.front(); front != frame || shown != tab {
		return
	}
	if t.spare != nil && t.spareDrawn && !t.spareReady {
		t.dropSpare()
	}
	t.planSpare()
}

// takeSpare gives a new tab, not yet in its frame, the spare page when it is
// ready in the tab's sign-in; the tab is the spare's from then on. A spare in
// another sign-in goes, and one in the new tab's is made. The start page
// ("/", which a start chooses) opens afresh, and so, on Windows, does a tab
// opened behind, in turn (window_tabs_views_ahead.go): placing and showing
// the spare's view held the window's thread too as keys were typed.
func (t *windowTabs) takeSpare(frame *tabFrame, fresh *appTab, behind bool) *appTab {
	spare := t.spare
	if spare == nil || !t.spareReady || spare.window == nil || !frame.adopted || fresh.path == "/" || behind && tabViewsInTurn {
		return fresh
	}
	if spare.signIn != fresh.signIn {
		t.dropSpare()
		t.planSpare()
		return fresh
	}
	t.spare, t.spareReady, t.spareDrawn = nil, false, false
	spare.id, spare.path, spare.opener, spare.signIn, spare.asksKeys = fresh.id, fresh.path, fresh.opener, fresh.signIn, fresh.asksKeys
	spare.back, spare.unusedSince = -1, time.Now()
	return spare
}

// goSpare has a tab that took the spare page go to its page: put in its
// frame, in view behind the shown tab as a page starting, it is told where,
// and says so once drawn there (Report). The next spare is made.
func (t *windowTabs) goSpare(frame *tabFrame, tab *appTab) {
	addTabView(frame, tab)
	t.startAwake(tab, tab.window)
	tab.going, tab.wentThere = tab.id+"."+strconv.Itoa(tab.startRound), false
	tab.window.DispatchWailsEvent(&application.CustomEvent{Name: spareTabGoEvent,
		Data: map[string]any{"window": tab.window.Name(), "path": tab.path, "token": tab.going}})
	t.planSpare()
}

// spareGoneAstray takes a tab that took the spare page and never said its
// page went there (its page started over meanwhile): it opens the page
// afresh, the page shown before it staying in front till then. One that
// told it is at the tab's page (spareWent), only slow to draw it, shows as
// far as it has come: opened afresh, a new page's tab lost what it held —
// what was typed after its ⌘N, the next ⌘N and the title typed after them —
// its page at its title 1.2 s after the press but drawn there only 5 s on,
// the window's thread busy (the Windows VM, 2026-12-07). Its word may be on
// its way still while the pages' words come late (pageWordsLate): it is
// waited for as long again, once — opened afresh 0.2 s before its word
// came, the pages' words then 6 s late, a new page's tab held none of the
// 52 keys typed after the next ⌘N (the same VM).
func (t *windowTabs) spareGoneAstray(tab *appTab) bool {
	if tab.going == "" || tab.wentThere || tab.window == nil || tab.host == nil {
		delete(astrayWaited, tab)
		return false
	}
	if late := pageWordsLate(); late > 0 && astrayWaited[tab] != tab.going {
		astrayWaited[tab] = tab.going
		frame, window := tab.host, tab.window
		time.AfterFunc(late, func() {
			onMain(func() {
				if frame.active == tab && tab.window == window && tab.host == frame && frame.shown != tab && !t.spareGoneAstray(tab) {
					t.showNow(frame, tab, frame.waitFocus)
				}
			})
		})
		return true
	}
	delete(astrayWaited, tab)
	tab.going = ""
	tab.window.SetURL(tab.path)
	t.startAwake(tab, tab.window)
	t.showChosen(tab.host, tab.host.waitFocus)
	return true
}

// astrayWaited are the tabs whose spare page's word was waited for once
// more, by the page it went to (spareGoneAstray).
var astrayWaited = map[*appTab]string{}

// spareWent takes the page of a tab that took the spare telling where it is
// before it has drawn there — its address (Report), or that it holds what is
// typed for the tab's page just made (Holding): at the tab's page, it has
// gone there.
func spareWent(tab *appTab, path string) {
	if tab.going == "" {
		return
	}
	told, err := url.Parse(path)
	wanted, err2 := url.Parse(tab.path)
	if err == nil && err2 == nil && told.Path == wanted.Path {
		tab.wentThere = true
	}
}

// dropSpare ends the spare page.
func (t *windowTabs) dropSpare() {
	if spare := t.spare; spare != nil {
		t.spare, t.spareReady, t.spareDrawn = nil, false, false
		t.dropTabWindow(spare)
	}
}

// spareLeaves takes the spare page out of a frame that closes, back into
// its own window, for the next new tab to put in its frame.
func (t *windowTabs) spareLeaves(frame *tabFrame) {
	if spare := t.spare; spare != nil && spare.host == frame && spare.window != nil {
		releaseTabView(spare.window)
		spare.host = nil
	}
}

// pageTabs are every tab's page the app has, the spare's among them.
func (t *windowTabs) pageTabs() []*appTab {
	if t.spare != nil {
		return append(t.allTabs(), t.spare)
	}
	return t.allTabs()
}

// tabOfWindow is the tab whose page a window is, the spare's too.
func (t *windowTabs) tabOfWindow(window application.Window) *appTab {
	if spare := t.spareOf(window); spare != nil {
		return spare
	}
	if _, tab := t.frameOf(window); tab != nil && tab.window != nil && window != nil && tab.window.ID() == window.ID() {
		return tab
	}
	return nil
}
