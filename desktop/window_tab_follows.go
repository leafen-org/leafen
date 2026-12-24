//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A server's tabs go with it to the address it moved to, once the window's own
// page has followed it there (server_addresses_desktop.go):
//
//   - a tab that isn't open is the row's to change: it opens at the new
//     address (web/src/lib/windowTabs/row.ts), signed in there as ever;
//   - the app's own page in a tab goes to its server's address by itself, its
//     storage being the app's; only the place it shows is written anew;
//   - a page the server's earlier address sent on by itself is there already;
//   - any other page is told where its server is now, so that what it still
//     holds goes there (shared-web/src/serverOrigin.ts), and opens again at the
//     new address once it says it holds nothing unsent, where it was read. One
//     that does hold something stays as it is, and is asked again later.
//
// What the pages keep at the earlier address comes along with the first of
// them (window_tab_carries.go).

// serverMovedScript tells a server's page where its server is now, which only
// the app does: no page or link reaches it.
func serverMovedScript(now string) string {
	said, err := json.Marshal(now)
	if err != nil {
		return ""
	}
	return `window.dispatchEvent(new CustomEvent("leafen:server-moved", { detail: ` + string(said) + ` }))`
}

// isAt says whether a tab's page is on a server's address now, wherever its
// place is.
func (tab *openTab) isAt(origin string) bool {
	parsed, err := url.Parse(tab.at)
	return err == nil && originOf(parsed) == origin
}

// serverMoved has the open tabs of a server follow it from where it was; under
// no lock.
func (t *windowTabs) serverMoved(profile, was string) {
	now := menuBarOrigin(profile)
	tabStores.leftAt(profile, was, now)
	window := links.appWindow()
	if window == nil || now == "" {
		return
	}
	t.mu.Lock()
	behind := []string{}
	for id, tab := range t.open {
		if tab.unseen || tab.place.Profile != profile || tab.origin == now {
			continue
		}
		if tab.place.Own || tab.isAt(now) {
			t.settles(tab, now)
		} else if !tab.failed {
			behind = append(behind, id)
		}
	}
	t.mu.Unlock()
	script := serverMovedScript(now)
	for _, id := range behind {
		onMain(func() { tabViewRun(window, id, script) })
	}
}

// settles has a tab be on its server's address now, where its page is already;
// under mu.
func (t *windowTabs) settles(tab *openTab, now string) {
	if tab.isAt(now) {
		tab.place.Address, tab.away = tab.at, false
	} else {
		tab.place.Address = addressNow(tab.place.Profile, tab.place.Address)
	}
	place := tab.place.Address
	if tab.says.Address != nil && !tab.isAt(now) {
		place = addressNow(tab.place.Profile, *tab.says.Address)
	}
	tab.origin, tab.says.Address = now, &place
	told := TabSays{ID: tab.place.ID, Address: &place}
	go tellRow(tabSaysEvent, told)
}

// TabFollowed says how a tab stands as its server's address changed: There, its
// page is at the new one; Gone, it has none now and opens there, with what the
// one before answered (shared-web/src/tabRest.ts). Neither: its page stays at
// the earlier address for now.
type TabFollowed struct {
	There  bool   `json:"there"`
	Gone   bool   `json:"gone"`
	Answer string `json:"answer"`
}

// tabUsedLately is how long after the last press in the tab shown its page is
// left to the person: what holds the keys lets go of them as it is asked.
const tabUsedLately = 10 * time.Second

// Follow has a tab's page at an address its server left go, where that loses
// nothing, for the row to open its place at the address the server is at now.
func (*Tabs) Follow(ctx context.Context, id string) (TabFollowed, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return TabFollowed{}, err
	}
	return tabs.follows(window, id), nil
}

func (t *windowTabs) follows(window *application.WebviewWindow, id string) TabFollowed {
	t.mu.Lock()
	tab := t.open[id]
	if tab == nil {
		t.mu.Unlock()
		return TabFollowed{Gone: true}
	}
	place, leaving, failed := tab.place, tab.leaving, tab.failed
	t.mu.Unlock()
	now := menuBarOrigin(place.Profile)
	if leaving != nil {
		<-leaving
		return TabFollowed{Gone: true}
	}
	if failed {
		// It has no page: its server didn't answer at the address it left.
		t.goneFrom(window, id, func() { removeTabView(window, id) })
		return TabFollowed{Gone: true}
	}
	t.mu.Lock()
	switch {
	case tab.origin != now && (tab.place.Own || tab.isAt(now)):
		t.settles(tab, now)
		fallthrough
	case tab.origin == now:
		t.mu.Unlock()
		return TabFollowed{There: true}
	case tab.away, t.shown == id && time.Since(tab.pressedAt) < tabUsedLately:
		t.mu.Unlock()
		return TabFollowed{}
	}
	t.mu.Unlock()
	onMain(func() { tabViewRun(window, id, serverMovedScript(now)) })
	answer, may := t.askToRest(window, id)
	if !may {
		return TabFollowed{}
	}
	t.goneFrom(window, id, func() { t.goes(window, id, tabStaysPageScript, pageLeaveWait) })
	tabStores.carries(window, place.Profile, place.User, carryWait, true)
	return TabFollowed{Gone: true, Answer: answer}
}

// goneFrom has a tab's page go by `let`, the window's ground seen in its place
// where it is the one shown, till it has one again.
func (t *windowTabs) goneFrom(window *application.WebviewWindow, id string, let func()) {
	shown := t.isShown(id)
	let()
	t.forget(id)
	t.mu.Lock()
	still := shown && (t.shown == "" || t.shown == id)
	if still {
		t.shown = id
	}
	t.mu.Unlock()
	if still {
		application.InvokeSync(func() { showTabView(window, id) })
	}
}

// awakeAt says whether a page of a server's is open in a store at an address.
func (t *windowTabs) awakeAt(profile, user, origin string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, tab := range t.open {
		if !tab.unseen && !tab.place.Own && !tab.failed && tab.place.Profile == profile && tab.place.User == user && tab.origin == origin {
			return true
		}
	}
	return false
}

// isEarlier says whether an address is one a profile's server left.
func isEarlier(profile, origin string) bool {
	return profile != localProfile && slices.Contains(menuBarSignIns.addresses(profile).Earlier, origin)
}
