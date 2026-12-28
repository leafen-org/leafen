//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"errors"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Which tab the window shows, and where each tab's page goes, as the row asks
// (window_tabs.go).
//
// Each ask of the row's comes to the app on its own, and may be taken up after
// one asked later: an app opened by a link, whose row asks for the start
// screen and then at once for the link's tab, was left with the start screen
// over the tab it had chosen (4 of 10 starts). So the row counts its asks, and
// what sets how something is — the tab shown, a tab's place, the tabs kept,
// where they are in the row, the words the app asks in — says its turn: the
// last asked stands.

// What the turns are of, but for those named where they are taken.
const (
	turnOfShown = "shown"
	// turnOfPlace is followed by the tab's id.
	turnOfPlace = "place "
)

// inTurn takes the turn of an ask of the row's, of one kind, and says whether
// it stands: false for one asked before the last taken.
func (t *windowTabs) inTurn(of string, turn int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stands(of, turn)
}

// stands is inTurn under mu.
func (t *windowTabs) stands(of string, turn int) bool {
	if turn < t.turns[of] {
		return false
	}
	t.turns[of] = turn
	return true
}

// TabShown says how a tab came to be shown: InBrowser, its place opened in
// this computer's browser instead, which keeps one account of a server in the
// window (window_tab_stores.go).
type TabShown struct {
	InBrowser bool `json:"inBrowser"`
}

// Show shows a tab, its web view made where there is none; "" for its id
// shows none, the window's own page seen: the start screen. One of an earlier
// turn than what the window shows is opened behind it.
func (*Tabs) Show(ctx context.Context, place TabPlace, turn int) (TabShown, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return TabShown{}, err
	}
	return tabs.showAsked(ctx, window, place, turn)
}

// showAsked does so, or opens the place in the browser where the window keeps
// another account of its server.
func (t *windowTabs) showAsked(ctx context.Context, window *application.WebviewWindow, place TabPlace, turn int) (TabShown, error) {
	err := t.showPlace(ctx, window, place, turn)
	if errors.Is(err, errOpensInBrowser) {
		go openVisitPlaceOnWeb(place.Profile, place.User, place.Address)
		tellPages(tabInBrowserEvent, place.Address)
		return TabShown{InBrowser: true}, nil
	}
	return TabShown{}, err
}

// tabInBrowserEvent tells the app's own pages that a place opened in the
// browser instead of a tab, for the start screen to say why.
const tabInBrowserEvent = "leafen:tab-in-browser"

// showPlace shows it in the window.
func (t *windowTabs) showPlace(ctx context.Context, window *application.WebviewWindow, place TabPlace, turn int) error {
	t.mu.Lock()
	if t.stands(turnOfShown, turn) {
		t.shown = place.ID
	}
	if place.ID == "" {
		t.mu.Unlock()
		t.show(window, "")
		return nil
	}
	tab, there := t.open[place.ID]
	failed := there && tab.failed
	var leaving chan struct{}
	if there {
		leaving = tab.leaving
	}
	t.mu.Unlock()
	if there && !failed && leaving == nil {
		// Asked for twice at once, it is made the once.
		<-tab.made
		t.show(window, place.ID)
		return nil
	}
	// Till it has a page, the window's ground is seen in its place, not the tab before it.
	ground := time.AfterFunc(tabGroundAfter, func() {
		onMain(func() {
			if tabs.isShown(place.ID) {
				showTabView(window, place.ID)
			}
		})
	})
	defer ground.Stop()
	if leaving != nil {
		// Pressed as it went to rest, it opens anew once that page has written down what it holds.
		<-leaving
	} else if failed {
		tabs.forget(place.ID)
		application.InvokeSync(func() { removeTabView(window, place.ID) })
	}
	if err := t.make(ctx, window, place); err != nil {
		return err
	}
	t.show(window, place.ID)
	return nil
}

// tabGroundAfter is how long a tab being opened leaves what was shown before it in sight.
const tabGroundAfter = 150 * time.Millisecond

// Go takes a tab to another address of its server's: another view of its
// place, or the line a link goes to; one of an earlier turn than the last is
// passed over.
func (*Tabs) Go(ctx context.Context, place TabPlace, turn int) error {
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	place.Address = addressNow(place.Profile, place.Address)
	address, origin, err := tabAddress(place)
	if err != nil {
		return err
	}
	tabs.mu.Lock()
	tab := tabs.open[place.ID]
	late := tab != nil && !tabs.stands(turnOfPlace+place.ID, turn)
	// A page at an address its server left goes only once it holds nothing (window_tab_follows.go).
	behind := tab != nil && !place.Own && tab.origin != origin && isEarlier(place.Profile, tab.origin)
	if tab != nil && !behind && !late {
		tab.place, tab.origin = place, origin
	}
	tabs.mu.Unlock()
	if tab == nil {
		return errNoTabs
	}
	if behind || late {
		return nil
	}
	onMain(func() { tabViewGo(window, place.ID, address) })
	return nil
}

// show shows a tab's web view, the one before it hidden, where the window is
// still to show that tab: text being composed there is its page's before it
// goes out of sight.
func (t *windowTabs) show(window *application.WebviewWindow, id string) {
	quickSearch.personMayHaveGone()
	application.InvokeSync(func() {
		if !t.isShown(id) {
			return
		}
		endTabComposing(window, "")
		showTabView(window, id)
		desktopBackground.serviceShown(id != "")
	})
}
