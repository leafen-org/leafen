//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A tab's page goes as a browser's closed tab does: taken to a blank page,
// which gives it its going — the moment it writes down on the device what it
// has not sent (app_leave.go) — and only then is its web view let go of. Its
// tab is out of sight at once. Before one rests it is asked whether it may,
// and what it needs to come back where it was read
// (shared-web/src/tabRest.ts): one that doesn't answer stays.

// tabRestWait is the most a page is given to answer whether it may rest: it
// waits up to five seconds for what it holds to be sent.
const tabRestWait = 8 * time.Second

// tabStaysPageScript is leavePageScript for a page whose tab stays — it
// rests, or the app ends and opens its tabs again —, which the page hears
// (tabStays, shared-web/src/tabRest.ts): nobody left it, so what it does as
// it is left for good it doesn't.
const tabStaysPageScript = `if (window.dispatchEvent(new CustomEvent("leafen:app-closes-page", { cancelable: true, detail: "tab-stays" }))) location.replace("about:blank");`

// tabClosesPageScript is leavePageScript for a page whose tab the person
// closed: what it would lose was asked about before (MayClose), so it asks
// nothing more.
const tabClosesPageScript = `if (window.dispatchEvent(new CustomEvent("leafen:app-closes-page", { cancelable: true, detail: "tab-closes" }))) location.replace("about:blank");`

// How long a tab's page is given to say whether closing it loses something:
// one that says nothing at all — stuck, of an earlier server's, an installed
// app's — isn't waited for longer than tabClosesWait; one that says it is
// finding out has up to tabClosesMost.
const (
	tabClosesWait = 1500 * time.Millisecond
	tabClosesMost = 4 * time.Second
)

// MayClose asks a tab's page whether closing it loses nothing of the person's
// (shared-web/src/tabRest.ts losesTab): "yes", "no", or "" where it doesn't
// answer or the tab has no page.
func (*Tabs) MayClose(ctx context.Context, id string) (string, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return "", err
	}
	return tabs.mayClose(window, id), nil
}

// mayClose does so.
func (t *windowTabs) mayClose(window *application.WebviewWindow, id string) string {
	t.waitAsked(id)
	_, may, answered := t.askTabWithin(window, id, func(ask string) string {
		return `window.dispatchEvent(new CustomEvent("leafen:tab-closes", { detail: ` + ask + ` }))`
	}, tabClosesWait, tabClosesMost)
	switch {
	case !answered:
		return ""
	case may:
		return "yes"
	}
	return "no"
}

// unsavedInTabs is how many of an account's open tabs on a server would lose
// something of the person's as they close, as each answers MayClose: a
// sign-out closes them all (the row's dropTabs), and asks over them in its one
// question. A tab of the app's own pages is the account's it shows now.
func (t *windowTabs) unsavedInTabs(window *application.WebviewWindow, profile, user string) int {
	t.mu.Lock()
	ids := []string{}
	for id, tab := range t.open {
		whose := tab.place.User
		if tab.says.User != nil {
			whose = *tab.says.User
		}
		if !tab.unseen && tab.place.Profile == profile && whose == user {
			ids = append(ids, id)
		}
	}
	t.mu.Unlock()
	var asking sync.WaitGroup
	var count sync.Mutex
	lost := 0
	for _, id := range ids {
		asking.Go(func() {
			if t.mayClose(window, id) == "no" {
				count.Lock()
				lost++
				count.Unlock()
			}
		})
	}
	asking.Wait()
	return lost
}

// Close closes a tab: its web view goes once its page has, behind.
func (*Tabs) Close(ctx context.Context, id string) error {
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	tabs.leave(window, id, tabClosesPageScript)
	return nil
}

// Rest asks a tab's page whether it may rest and lets it go where it may,
// giving its answer, for the row to keep with the tab.
func (*Tabs) Rest(ctx context.Context, id string) (TabRested, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return TabRested{}, err
	}
	answer, may := tabs.askToRest(window, id)
	if !may || tabs.isShown(id) {
		return TabRested{}, nil
	}
	tabs.leave(window, id, tabStaysPageScript)
	return TabRested{Rested: true, Answer: answer}, nil
}

// OpenOnWeb opens the place of a tab in this computer's browser, signed in as
// its account: the place the row has of it, for one whose page isn't there.
func (*Tabs) OpenOnWeb(ctx context.Context, place TabPlace) error {
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	go tabs.openOnWeb(window, place)
	return nil
}

// openOnWeb does so once the server has all that was changed in the tab,
// which the browser can't read here; where it hasn't, the person is told, and
// may have it tried again.
func (t *windowTabs) openOnWeb(window *application.WebviewWindow, place TabPlace) {
	for !t.isSent(window, place.ID) {
		words := currentWords()
		if !askOverWindow(window, TabAsk{Title: words.say("page.notOnWebYet"), Detail: words.say("page.notOnWebYetWhy"),
			Yes: words.say("page.tryAgain"), No: words.say("page.cancel")}) {
			return
		}
	}
	t.mu.Lock()
	if tab := t.open[place.ID]; tab != nil {
		place = tab.place
		if tab.says.Address != nil {
			place.Address = *tab.says.Address
		}
	}
	t.mu.Unlock()
	openVisitPlaceOnWeb(place.Profile, place.User, place.Address)
}

// isSent says whether the server has all that was changed in a tab, as its
// page answers. A tab whose page isn't there holds nothing, and of a server's
// page that doesn't answer — an installed app's, of an earlier server — none
// is known; the app's own pages always answer.
func (t *windowTabs) isSent(window *application.WebviewWindow, id string) bool {
	t.waitAsked(id)
	t.mu.Lock()
	tab := t.open[id]
	if tab == nil {
		t.mu.Unlock()
		return true
	}
	own, first := tab.place.Own, tabRestWait
	if at, err := url.Parse(tab.place.Address); err == nil && !own && strings.HasPrefix(at.Path, "/a/") {
		first = tabClosesWait
	}
	t.mu.Unlock()
	said, may, answered := t.askTabWithin(window, id, asksToRest, first, tabRestWait)
	if !answered {
		return !own
	}
	answer := struct {
		Sent bool `json:"sent"`
	}{}
	_ = json.Unmarshal([]byte(said), &answer)
	return may || answer.Sent
}

func (t *windowTabs) isShown(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.shown == id
}

// askToRest asks a tab's page whether it holds nothing unsent, and gives its
// answer as it wrote it; false where it does, or didn't answer.
func (t *windowTabs) askToRest(window *application.WebviewWindow, id string) (string, bool) {
	return t.askTab(window, id, asksToRest)
}

// asksToRest is the script that asks a page so.
func asksToRest(ask string) string {
	return `window.dispatchEvent(new CustomEvent("leafen:tab-rests", { detail: ` + ask + ` }))`
}

// askTab asks a tab's page by a script, made with the ask's number, and gives
// its answer as it wrote it; false where it said no, or didn't answer.
func (t *windowTabs) askTab(window *application.WebviewWindow, id string, script func(ask string) string) (string, bool) {
	said, may, _ := t.askTabWithin(window, id, script, tabRestWait, tabRestWait)
	return said, may
}

// askTabWithin does so, waiting no longer than first for the page to say
// anything, and, where it says it is finding out (`may: null`), no longer than
// most for its answer; it says whether the page gave one.
func (t *windowTabs) askTabWithin(window *application.WebviewWindow, id string, script func(ask string) string, first, most time.Duration) (said string, may, answered bool) {
	t.mu.Lock()
	tab := t.open[id]
	if tab == nil || tab.leaving != nil || tab.rest != nil {
		t.mu.Unlock()
		return "", false, false
	}
	tab.asked++
	asked, answer := tab.asked, make(chan string, 1)
	tab.rest = answer
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		tab.rest = nil
		t.mu.Unlock()
	}()
	onMain(func() {
		tabViewRun(window, id, script(strconv.Itoa(asked)))
	})
	late := time.After(first)
	for {
		select {
		case text := <-answer:
			reading := struct {
				Ask int   `json:"ask"`
				May *bool `json:"may"`
			}{}
			if json.Unmarshal([]byte(text), &reading) != nil || reading.Ask != asked {
				continue
			}
			if reading.May == nil {
				late = time.After(most)
				continue
			}
			return text, *reading.May, true
		case <-late:
			return "", false, false
		}
	}
}

// waitAsked waits for a tab's page to have answered what it was asked just
// now, which it does first.
func (t *windowTabs) waitAsked(id string) {
	for until := time.Now().Add(tabRestWait); t.isAsked(id) && time.Now().Before(until); {
		time.Sleep(50 * time.Millisecond)
	}
}

// isAsked says whether a tab's page is asked something now.
func (t *windowTabs) isAsked(id string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[id]
	return tab != nil && tab.rest != nil
}

// answered hears a tab's page's answer to whether it may rest.
func (t *windowTabs) answered(id, answer string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tab := t.open[id]; tab != nil && tab.rest != nil {
		select {
		case tab.rest <- answer:
		default:
		}
	}
}

// leave has a tab's page go by a script of the two, then lets go of its web
// view, behind; another tab made meanwhile for the same place has one of its
// own.
func (t *windowTabs) leave(window *application.WebviewWindow, id, script string) {
	go t.goes(window, id, script, pageLeaveWait)
}

// goes has a tab's page go and lets go of its web view once it has, or after
// wait.
func (t *windowTabs) goes(window *application.WebviewWindow, id, script string, wait time.Duration) {
	t.mu.Lock()
	tab := t.open[id]
	if tab == nil {
		t.mu.Unlock()
		return
	}
	if leaving := tab.leaving; leaving != nil {
		// It goes already: whoever asks again waits for that.
		t.mu.Unlock()
		<-leaving
		return
	}
	gone, let := make(chan struct{}), make(chan struct{})
	tab.loaded, tab.leaving = gone, let
	defer close(let)
	if t.shown == id {
		t.shown = ""
	}
	t.mu.Unlock()
	pagesGoing(true)
	defer pagesGoing(false)
	onMain(func() {
		endTabComposing(window, id)
		tabViewLeaves(window, id)
		tabViewRun(window, id, script)
	})
	select {
	case <-gone:
	case <-time.After(wait):
	}
	application.InvokeSync(func() { removeTabView(window, id) })
	t.forget(id)
}

// allGo has every tab's page go at once as the app ends, and waits for them:
// the tabs are there again as it opens.
func (t *windowTabs) allGo(window *application.WebviewWindow, wait time.Duration) {
	t.mu.Lock()
	ids := make([]string, 0, len(t.open))
	for id := range t.open {
		ids = append(ids, id)
	}
	t.mu.Unlock()
	var going sync.WaitGroup
	for _, id := range ids {
		going.Go(func() { t.goes(window, id, tabStaysPageScript, wait) })
	}
	going.Wait()
}
