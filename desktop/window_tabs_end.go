//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The person ending the app — ⌘Q, the tray's Quit, an update's restart —
// closes every tab, so each page is asked what closing it is asked (MayClose):
// where one would lose something of theirs, that tab is shown and the app asks
// over it, and goes on where they keep it. Ending with the computer nothing is
// asked, as the system doesn't wait.
//
// The app puts the question itself, over its window, with the words the row
// gave as it started (Words): the row only shows the tab, so one that is
// stuck, loads again or has gone never keeps the app from ending.

// tabsEndingEvent has the row show a tab, by its id, that the app asks about
// before it ends.
const tabsEndingEvent = "leafen:tabs-ending"

// tabShownWait is how long the row is given to show it: the question comes
// then over whatever is shown.
const tabShownWait = time.Second

// tabsEnding is the question, one at a time.
var tabsEnding struct {
	mu     sync.Mutex
	asking bool
	// let: the person let everything go, so ending isn't asked about again.
	let   bool
	words TabAsk
}

// tabsLetEnd asks, and says whether the app may end. Asked already, it brings
// the question forward and says no: its answer ends the app.
func tabsLetEnd() bool {
	window := links.appWindow()
	tabsEnding.mu.Lock()
	if !windowHasTabs || window == nil || tabsEnding.let {
		tabsEnding.mu.Unlock()
		return true
	}
	asking, words := tabsEnding.asking, tabsEnding.words
	tabsEnding.asking = true
	tabsEnding.mu.Unlock()
	if asking {
		onMain(func() { showWindowForLink(window) })
		return false
	}
	let := true
	for _, id := range tabs.thatLose(window) {
		onMain(func() { showWindowForLink(window) })
		tellRow(tabsEndingEvent, id)
		for until := time.Now().Add(tabShownWait); !tabs.isShown(id) && time.Now().Before(until); {
			time.Sleep(20 * time.Millisecond)
		}
		if let = askOverWindow(window, words); !let {
			break
		}
	}
	tabsEnding.mu.Lock()
	tabsEnding.asking, tabsEnding.let = false, let
	tabsEnding.mu.Unlock()
	return let
}

// tabsAskedToEnd says whether the app may end now; where that isn't known yet
// it asks, and has the app asked to end again once it may.
func tabsAskedToEnd() bool {
	tabsEnding.mu.Lock()
	let := tabsEnding.let || !windowHasTabs || links.appWindow() == nil
	tabsEnding.mu.Unlock()
	if !let {
		go func() {
			if tabsLetEnd() {
				application.Get().Quit()
			}
		}()
	}
	return let
}

// tabsGoOn says the app didn't end after all: the next time it is asked about
// again.
func tabsGoOn() {
	tabsEnding.mu.Lock()
	defer tabsEnding.mu.Unlock()
	tabsEnding.let = false
}

// Words keeps the words of the question asked before the app ends, in the
// person's language: the row gives them as it starts and as that changes.
func (*Tabs) Words(ctx context.Context, ending TabAsk, turn int) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	tabsEnding.mu.Lock()
	defer tabsEnding.mu.Unlock()
	if tabs.inTurn("words", turn) {
		tabsEnding.words = ending
	}
	return nil
}

// thatLose are the tabs whose pages say closing them loses something, all
// asked at once, in no order.
func (t *windowTabs) thatLose(window *application.WebviewWindow) []string {
	t.mu.Lock()
	started, ids := t.started, []string{}
	for id, tab := range t.open {
		if !tab.unseen && !tab.failed {
			ids = append(ids, id)
		}
	}
	t.mu.Unlock()
	if !started {
		// No words to ask in, and nothing typed before there was a row.
		return nil
	}
	var mu sync.Mutex
	var asking sync.WaitGroup
	lose := []string{}
	for _, id := range ids {
		asking.Go(func() {
			if t.mayClose(window, id) == "no" {
				mu.Lock()
				lose = append(lose, id)
				mu.Unlock()
			}
		})
	}
	asking.Wait()
	slices.Sort(lose)
	return lose
}
