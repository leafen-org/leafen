//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"net/url"
	"strings"
	"time"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/devicecode"
)

// Where a tab's page may go, and how it is signed in. A server's page in a
// tab is signed in as its tab's account by a one-time device code the app
// makes with the sign-in it keeps: every tab on a server shares that server's
// sign-in, as a browser's do, and a code that finds it there goes straight
// on. A link to anywhere else on the servers the window knows opens beside
// the tab; outside them, in the browser (web/src/lib/windowTabs/opening.ts
// says which is which: the app hands it the address).

// tabSignInWait is the most a tab waits for its code: past it the page opens
// as it is, at the server's own sign-in where it needs one.
const tabSignInWait = 8 * time.Second

// signedInTabAddress is a server's place behind the page of a device code
// that signs the tab in there, or the place itself where no code is made.
func signedInTabAddress(ctx context.Context, place TabPlace, origin, address string) string {
	ctx, cancel := context.WithTimeout(ctx, tabSignInWait)
	defer cancel()
	token := keptToken(place.Profile, place.User)
	if token == "" {
		return address
	}
	code := makeDeviceCode(ctx, origin, menuBarSignIns.identity(origin), token)
	if page, ok := app.DeviceCodePage(code, strings.TrimPrefix(address, origin)); code != "" && ok {
		return markedPage(place.Profile, origin+page)
	}
	return address
}

// passesThroughTab says whether a server's path is one a tab only passes
// through: a device code's page, a sign-in and its way back.
func passesThroughTab(path string) bool {
	return strings.HasPrefix(path, devicecode.PagePath) || strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/auth/") ||
		path == "/login" || path == "/signup"
}

// What tabWay says of a navigation of a tab's whole page.
const (
	tabGoesOn   = iota // the page goes there
	tabOpens           // it opens in a tab of its own, or in the browser, this one staying
	tabSignsIn         // the server's sign-in there ended: the tab goes there again by a fresh code
	tabSignsOut        // the window's own page signs the tab's account out, the tab staying till it has
	tabGoesNowhere
)

// tabWay decides a navigation of a tab's whole page: the page going by itself
// or by a link pressed (link), one pressed for a new tab (newTab), a redirect
// of one let go on (redirected), or by its script (script), as the system
// says: false where it doesn't say, and for one back or forward. to is where
// it goes instead.
//
//   - within its server the tab goes on, from a service to another of its
//     places and to another service's the page itself leads to; but a
//     service's page leading to one of the pages opens that apart, as the
//     pages are the app's own there, and so does an installed app's leading
//     by itself to any place that isn't the app's (leavesApp);
//   - a link pressed for a new tab opens beside it;
//   - a server's sign-in screen, the first time, is gone to again with a
//     fresh code, at the place it would sign in to: the sign-in there ended;
//   - a server's sign-out is the window's own page's to do
//     (window_tab_signs_out.go);
//   - the app's own page goes on within itself;
//   - a redirect goes on, as it left from somewhere the tab was let go to: a
//     sign-in that asks another site, where the tab goes on (away) till it is
//     back; and so does the page its server answers with at an address it
//     left, which takes the tab's sign-in to the one it is at now;
//   - elsewhere, a press opens it apart, and so does the page leaving by
//     itself: its script, a form.
func tabWay(tab *openTab, address string, link, newTab, redirected, script bool) (way int, to string) {
	parsed, err := url.Parse(address)
	if err != nil {
		return tabGoesNowhere, ""
	}
	if parsed.Scheme == "about" || parsed.Scheme == "blob" {
		return tabGoesOn, ""
	}
	own := windowOwnPage(parsed)
	here := own && tab.place.Own || !own && !tab.place.Own && originOf(parsed) == tab.origin
	switch {
	case newTab && link:
		return tabOpens, tab.asAddress(parsed, address)
	case here && own:
		return tabGoesOn, ""
	case own:
		// A server's page, or one a sign-in took its tab to, has no business on the app's own pages, a redirect's neither.
		return tabGoesNowhere, ""
	case here && strings.TrimSuffix(parsed.Path, "/") == signOutPath:
		return tabSignsOut, address
	case here && (parsed.Path == "/login" || parsed.Path == "/signup"):
		next := parsed.Query().Get("next")
		if tab.signInsBack == 0 && strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") {
			return tabSignsIn, tab.origin + next
		}
		return tabGoesOn, ""
	case here && tab.showsService() && !redirected && !passesThroughTab(parsed.Path) && (!app.ServicePlace(parsed.Path) || script && tab.leavesApp(parsed)):
		return tabOpens, address
	case here, redirected, tab.away, tab.serverMoved(parsed, link):
		return tabGoesOn, ""
	}
	if kind, _ := newWindowKindOf(address); kind != newWindowOutside {
		return tabGoesNowhere, ""
	}
	return tabOpens, address
}

// serverMoved says whether a tab's page goes by itself to where its server
// says it is now (internal/app/address_handoff_pages.go). The tab is away
// from there on, as after any redirect: what it opens is not opened as the
// account at an address its server alone named, till the window's own page
// has followed the server there (web/src/lib/addressChangeFollow.ts).
func (tab *openTab) serverMoved(to *url.URL, link bool) bool {
	return !tab.place.Own && !link && (to.Scheme == "https" || to.Scheme == "http") && app.AddressHandoffArrival(to.Path)
}

// leavesApp says whether an installed app's page goes to a place of its
// server's that isn't the app's: by its script, what the app asked to have
// opened, a guide of the server's or another service's page, which a browser
// opens in a tab of its own. The app stays where it is.
func (tab *openTab) leavesApp(to *url.URL) bool {
	at, err := url.Parse(tab.at)
	return err == nil && appPlaceOf(at.Path) != "" && appPlaceOf(to.Path) != appPlaceOf(at.Path)
}

// appPlaceOf is the place of the installed app a path is in, "/a/<slug>/", and
// "" for a path of none: what is under "/a/_…" is the platform's own.
func appPlaceOf(path string) string {
	under, ok := strings.CutPrefix(path, "/a/")
	slug, _, _ := strings.Cut(under, "/")
	if !ok || slug == "" || strings.HasPrefix(slug, "_") {
		return ""
	}
	return "/a/" + slug + "/"
}

// showsService says whether a tab was opened on a service's place.
func (tab *openTab) showsService() bool {
	parsed, err := url.Parse(tab.place.Address)
	return err == nil && app.ServicePlace(parsed.Path)
}

// holds says whether an address is on the tab's server, or the app's own for
// a page of its own.
func (tab *openTab) holds(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	return tab.place.Own && windowOwnPage(parsed) || originOf(parsed) == tab.origin
}

// asks is what the tab's page asks to open: as the tab's account on its
// server, and as nobody's anywhere else.
func (tab *openTab) asks(address string) TabOpen {
	asked := TabOpen{Address: address, From: "tab", Beside: tab.place.ID}
	if tab.holds(address) {
		asked.Profile, asked.User = tab.place.Profile, tab.place.User
	}
	return asked
}

// asAddress is an address of a tab's as the row reads one: on its server,
// not at the app's own page's.
func (tab *openTab) asAddress(parsed *url.URL, address string) string {
	if windowOwnPage(parsed) {
		return tab.origin + strings.TrimPrefix(address, ownPageOrigin)
	}
	return address
}

// tabGoes decides a navigation of a tab's whole page (tabWay) and does what
// it says instead of one it stops; says whether the page goes on. Asked on
// the main thread, as the web view waits for the answer.
func tabGoes(id, address string, link, newTab, redirected, script bool) bool {
	if id == tabRow {
		return address == tabRowOpening().address
	}
	tabs.mu.Lock()
	tab := tabs.open[id]
	if tab == nil || tab.leaving != nil {
		// On its way out it goes to the blank page alone.
		tabs.mu.Unlock()
		return tab != nil && address == "about:blank"
	}
	if tab.failed {
		tabs.mu.Unlock()
		return address == ownPageOrigin+tabFailedPage
	}
	if tab.unseen {
		defer tabs.mu.Unlock()
		return address == tab.place.Address || tab.goesOn(address)
	}
	way, to := tabWay(tab, address, link, newTab, redirected, script)
	if parsed, err := url.Parse(address); way == tabGoesOn && !tab.holds(address) && (redirected || err == nil && tab.serverMoved(parsed, link)) {
		tab.away = true
	}
	place, asked := tab.place, tab.asks(to)
	if way == tabSignsIn {
		tab.signInsBack++
		place.Address = to
	}
	tabs.mu.Unlock()
	switch way {
	case tabGoesOn:
		return true
	case tabOpens:
		go tabs.ask(asked)
	case tabSignsIn:
		go signTabInAgain(place)
	case tabSignsOut:
		go signOutFromTab(place, to)
	}
	return false
}

// signTabInAgain takes a tab whose server's sign-in ended to its place with a
// fresh code. Where the server no longer takes the sign-in the app keeps for
// the account either, the tab stays as it is and the window's own page is
// told, to learn it there: the account's tabs then wait for it to sign in
// again in the window (window_tabs_ended.go), and its server's own sign-in
// doesn't sign the tab alone in, an account the app no longer keeps.
func signTabInAgain(place TabPlace) {
	window := links.appWindow()
	address, origin, err := tabAddress(place)
	if window == nil || err != nil || isEarlier(place.Profile, origin) {
		// At an address its server left it goes with it instead (window_tab_follows.go).
		return
	}
	if token := keptToken(place.Profile, place.User); token != "" {
		ctx, cancel := context.WithTimeout(context.Background(), tabSignInWait)
		code, refused := deviceCodeOrRefused(ctx, origin, menuBarSignIns.identity(origin), token)
		cancel()
		if refused && tellServerGoesOn(context.Background(), place.Profile, origin, menuBarSignIns.identity(origin)) {
			return
		}
		if refused {
			tellPages(tabSignInRefusedEvent, map[string]string{"profile": place.Profile, "user": place.User})
			return
		}
		if page, ok := app.DeviceCodePage(code, strings.TrimPrefix(address, origin)); code != "" && ok {
			address = markedPage(place.Profile, origin+page)
		}
	}
	onMain(func() { tabViewGo(window, place.ID, address) })
}

// tabSignInRefusedEvent tells the app's own pages that the server refused the
// sign-in the app keeps for an account (web/src/lib/windowTab.ts).
const tabSignInRefusedEvent = "leafen:tab-sign-in-refused"

// tabLateOpens is how long after the last press in it one of Leafen's own
// screens may still open a place of its own: one made meanwhile, as a new file
// copied on the server.
const tabLateOpens = time.Minute

// tabAsksWindow takes a tab's page asking for a window of its own — a link
// meant for one, window.open — at an address, pressed saying whether the
// person's press asks, as the engine has it. It says whether it was taken: a
// window a press has the page fill itself, with no address yet, is the
// system's to open. What no press asks for opens nothing, so a site embedded
// in a page, or an app someone made, opens no tabs by itself; but one of
// Leafen's own screens may once, late (mayOpenLate).
func tabAsksWindow(id, address string, pressed bool) bool {
	kind, _ := newWindowKindOf(address)
	if kind == newWindowPageMade && pressed {
		return false
	}
	parsed, err := url.Parse(address)
	if err != nil || kind == newWindowPageMade {
		return true
	}
	tabs.mu.Lock()
	tab := tabs.open[id]
	opens := tab != nil && (pressed || tab.mayOpenLate(address))
	var asked TabOpen
	if opens {
		asked = tab.asks(tab.asAddress(parsed, address))
		tab.pressedAt = time.Time{}
	}
	tabs.mu.Unlock()
	if opens {
		go tabs.ask(asked)
	}
	return true
}

// mayOpenLate says whether a tab's page may open an address with no press
// behind it: one of Leafen's own screens — a page, or a service's but an
// installed app's —, at a place of the same server's, once within a minute of
// the last press in the page itself (tabHeard). Where the engine doesn't
// say which frame asks, what is left is a site embedded there opening one
// place of this server's.
func (tab *openTab) mayOpenLate(address string) bool {
	if tab.away || tab.failed || tab.pressedAt.IsZero() || time.Since(tab.pressedAt) > tabLateOpens || !tab.holds(address) {
		return false
	}
	at := tab.place.Address
	if tab.says.Address != nil {
		at = *tab.says.Address
	}
	parsed, err := url.Parse(at)
	return tab.place.Own || err == nil && !strings.HasPrefix(parsed.Path, "/a/")
}

// windowOwnPage says whether an address is the window's own page's (the
// packaged client's, new_window.go newWindowKindOf).
func windowOwnPage(parsed *url.URL) bool {
	kind, _ := newWindowKindOf(parsed.String())
	return kind == newWindowAppPage
}

// originOf is a web address's server, "" for any other.
func originOf(parsed *url.URL) string {
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
