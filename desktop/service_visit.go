//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/devicecode"
)

// A service beside the pages — the messenger, the drive and its documents, an
// app the platform installed — in the app's window (service_window.go). Its
// screens are the server's own pages, at the server's own address, not the
// window's: the window goes there (a visit) and comes back to its own page
// for the start screen and the pages. So:
//
//   - it is signed in there as the window's account, by a one-time device
//     code the window's page makes as it sends the window there
//     (web/src/lib/serviceWindow.ts): the server's address keeps a sign-in of
//     its own in the window, apart from the window's page, and a code that
//     finds it signed in already goes straight on;
//   - the app draws the title bar itself, as such a page can't tell it what
//     it shows: the name the window's page gave the service the address is
//     under, kept for as long as the window stays on that server;
//   - the title bar's buttons are the app's, each once the page holds nothing
//     unsent (service_visit_press.go);
//   - where the page goes decides the rest (visitGoes);
//   - a place the app is asked to show while there (a link, a notice) takes
//     the window back to its own page, which takes it, or straight to a
//     service of the same server's.
//
// Every page the window shows carries data-leafen-app-window on its root
// element (service_visit_darwin.m, service_visit_windows.go), which a
// service's screens read to leave out what the title bar holds
// (shared-web/src/appWindow.ts).

// VisitWords are what the title bar says during a visit, in the language of
// the window's page that sent it there: its buttons, what it says while a
// press waits for the page, and the name of each service by the path it
// answers under ("/messenger/", an installed app's "/a/<slug>/").
type VisitWords struct {
	Start    string            `json:"start"`
	Services string            `json:"services"`
	OnWeb    string            `json:"onWeb"`
	Sending  string            `json:"sending"`
	Leaving  string            `json:"leaving"`
	Stop     string            `json:"stop"`
	Names    map[string]string `json:"names"`
}

// ServiceAsked is a service's place the window's page sends the window to:
// on the server it reaches at Origin, that server's profile in the app, its
// name in the window's page (Server, window_place.go) and the account there,
// with the device code that signs the window in there ("" where the server's
// rules make none).
type ServiceAsked struct {
	Origin  string     `json:"origin"`
	Profile string     `json:"profile"`
	Server  string     `json:"server"`
	User    string     `json:"user"`
	Code    string     `json:"code"`
	Place   string     `json:"place"`
	Words   VisitWords `json:"words"`
}

// serviceVisit is the window's visit, while it is on.
type serviceVisit struct {
	mu                            sync.Mutex
	on                            bool
	origin, profile, server, user string
	words                         VisitWords
	// shownAt is the service path whose name the title bar shows, and
	// shownPath the path it was drawn for.
	shownAt, shownPath string
	// signInsBack counts the visit's sign-in screens sent back to the window's
	// page for a fresh code: one, so a server that takes none leaves its own;
	// sentBack is the last one's server, account and time.
	signInsBack int
	sentBack    struct {
		origin, user string
		at           time.Time
	}
	// waiting is a press of the title bar's waiting for the page.
	waiting *visitWait
}

var visit = &serviceVisit{}

// unnamedService is the title bar's name for a service the window's page
// named none for.
const unnamedService = "Leafen"

// signInAgainWithin is how soon after a visit's sign-in was sent back for a
// fresh code another visit of the same account takes the server's own.
const signInAgainWithin = 30 * time.Second

var errNoVisit = errors.New("only the app's window goes to the services beside the pages")

// OpenService sends the app's window to a service's place, asked by the
// window's page: the title bar names it as the window goes.
func (bar *ServiceBar) OpenService(ctx context.Context, asked ServiceAsked) error {
	window := serviceWindowCalling(ctx)
	if window == nil {
		return errNoVisit
	}
	origin, ok := browserOrigin(asked.Origin)
	place, err := url.Parse(asked.Place)
	if !ok || err != nil || !strings.HasPrefix(asked.Place, "/") || strings.HasPrefix(asked.Place, "//") ||
		len(asked.Place) > maxLinkLength || !app.ServicePlace(place.Path) || asked.User == "" {
		return errors.New("only a service's place on a server opens")
	}
	address := origin + asked.Place
	if asked.Code != "" {
		page, ok := app.DeviceCodePage(asked.Code, asked.Place)
		if !ok {
			return errors.New("only a device code's page opens")
		}
		address = markedPage(asked.Profile, origin+page)
	}
	visit.mu.Lock()
	// A visit with no code, or one soon after the same account's sign-in was
	// sent back for a fresh code, leaves the server's sign-in where it is:
	// nothing fresher would come of it.
	again := visit.sentBack.origin == origin && visit.sentBack.user == asked.User && time.Since(visit.sentBack.at) < signInAgainWithin
	visit.on, visit.origin, visit.profile, visit.server, visit.user, visit.words = true, origin, asked.Profile, asked.Server, asked.User, asked.Words
	visit.signInsBack, visit.shownAt = 0, ""
	if asked.Code == "" || again {
		visit.signInsBack = 1
	}
	visit.mu.Unlock()
	// Where the window is from now, for the app's next start (window_place.go).
	keepVisitPlace(asked.Place)
	bar.say(false)
	onMain(func() {
		visit.draw(window, place.Path)
		followPageGround(window, true)
		window.SetURL(address)
	})
	return nil
}

// visiting says whether the window is on a visit.
func (v *serviceVisit) visiting() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.on
}

// nameAt is the name of the service a path is under, the longest of the
// paths named that it is under; "" for none.
func (v *serviceVisit) nameAt(path string) (string, string) {
	at, name := "", ""
	for prefix, named := range v.words.Names {
		if strings.HasPrefix(path, prefix) && len(prefix) > len(at) {
			at, name = prefix, named
		}
	}
	return at, name
}

// draw has the title bar name the service at path, or Leafen's own name for
// one the window's page named none for; on the main thread.
func (v *serviceVisit) draw(window *application.WebviewWindow, path string) {
	v.mu.Lock()
	at, name := v.nameAt(path)
	v.shownAt, v.shownPath = at, path
	words := ServiceBarWords{Name: name, Start: v.words.Start, Services: v.words.Services, OnWeb: v.words.OnWeb}
	if words.Name == "" {
		words.Name = unnamedService
	}
	if wait := v.waiting; wait != nil {
		words = wait.words(v.words, words)
	}
	v.mu.Unlock()
	showBar(window, &words)
}

// committed follows the window's page to where it went: back on the window's
// own page the visit ends; on a service of the visit's server the title bar
// names it and draws itself as its ground — the visit's again where the
// window went back or forward to it. Either is where the window is, for the
// app's next start (window_place.go).
func (v *serviceVisit) committed(window *application.WebviewWindow, address string) {
	parsed, err := url.Parse(address)
	if err != nil {
		return
	}
	own, service := windowOwnPage(parsed), false
	v.mu.Lock()
	if v.origin != "" && originOf(parsed) == v.origin && app.ServicePlace(parsed.Path) {
		// Back or forward to the last visit's service, the visit goes on.
		service, v.on = true, true
	}
	on := v.on
	v.mu.Unlock()
	switch {
	case on && own:
		windowPlace.backOnOwnPage(parsed)
		onMain(func() { v.end(window) })
	case service:
		keepVisitAddress(address)
		serviceBar.say(false)
		onMain(func() {
			v.draw(window, parsed.Path)
			followPageGround(window, true)
		})
	}
}

// end ends the visit: the window's page draws the title bar again. Its
// server, account and words stay for the window going back to it.
func (v *serviceVisit) end(window *application.WebviewWindow) {
	v.mu.Lock()
	wasOn := v.on
	v.on, v.shownAt, v.shownPath = false, "", ""
	if v.waiting != nil {
		v.waiting.stopped = true
		v.waiting = nil
	}
	v.mu.Unlock()
	if wasOn {
		followPageGround(window, false)
		showBar(window, nil)
	}
}

// visitResumes says whether the window's own page going to an address goes
// back to the last visit — a service of its server, as going back or forward
// there does — which the window then follows (visit.committed).
func visitResumes(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	visit.mu.Lock()
	defer visit.mu.Unlock()
	return visit.origin != "" && originOf(parsed) == visit.origin && app.ServicePlace(parsed.Path)
}

// windowOwnPage says whether an address is the window's own page's (the
// packaged client's, new_window.go newWindowKindOf).
func windowOwnPage(parsed *url.URL) bool {
	kind, _ := newWindowKindOf(parsed.String())
	return kind == newWindowAppPage
}

func originOf(parsed *url.URL) string {
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

// What visitGoes says of a navigation in the window (new_window_darwin.m,
// new_window_windows.go).
const (
	visitLeaves = iota // not the visit's: the window's other rules decide
	visitGoesOn        // the page goes there
	visitStops         // the app took it elsewhere
)

// What the app does with a navigation it stops (visitWay).
const (
	visitStaysPut   = iota
	visitOnWeb      // the address opens in the browser, signed in
	visitWindowPage // the window's own page opens at the path given
	visitFreshCode  // the same, for a fresh code: the server's sign-in there ended
)

// visitWay decides where the window's page may go during a visit — on a
// server (origin), its sign-in screens sent back already (signInsBack) — for
// a navigation of its whole page to an address: a link pressed (link), one
// pressed for a new tab (newTab), or the page going by itself. It says what
// visitGoes answers and, for a navigation stopped, what the app does instead
// and where:
//
//   - a place of the visit's server pressed for a new tab opens in the
//     browser, signed in, as a link to one of the window's own pages does;
//   - the server's services, its device codes' pages and its own requests
//     (a sign-in's way back) stay in the window;
//   - its sign-in screen, the first time in a visit, goes back to the
//     window's page at the place it would sign in to, which comes again with
//     a fresh code: the server's sign-in there ended;
//   - any other place of that server's — a page, the account, a sign-out —
//     is the window's own page's, which shows it with its own sign-in;
//   - elsewhere the window's rules for links decide (new_window.go).
func visitWay(origin string, signInsBack int, address string, link, newTab bool) (goes, does int, to string) {
	parsed, err := url.Parse(address)
	if err != nil || origin == "" || originOf(parsed) != origin {
		return visitLeaves, visitStaysPut, ""
	}
	path := parsed.Path
	switch {
	case newTab && link:
		return visitStops, visitOnWeb, address
	case app.ServicePlace(path), strings.HasPrefix(path, devicecode.PagePath), strings.HasPrefix(path, "/api/"):
		return visitGoesOn, visitStaysPut, ""
	case path == "/login" || path == "/signup":
		next := parsed.Query().Get("next")
		nextPath, _, _ := strings.Cut(next, "?")
		if signInsBack > 0 || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || !app.ServicePlace(nextPath) {
			return visitGoesOn, visitStaysPut, ""
		}
		return visitStops, visitFreshCode, next
	}
	own := parsed.RequestURI()
	if parsed.Fragment != "" {
		own += "#" + parsed.EscapedFragment()
	}
	return visitStops, visitWindowPage, own
}

// visitGoes decides a navigation of the window's whole page on a visit
// (visitWay) and does what it says instead of one it stops.
func visitGoes(window *application.WebviewWindow, address string, link, newTab bool) int {
	visit.mu.Lock()
	defer visit.mu.Unlock()
	if !visit.on {
		return visitLeaves
	}
	goes, does, to := visitWay(visit.origin, visit.signInsBack, address, link, newTab)
	switch does {
	case visitOnWeb:
		go openVisitPlaceOnWeb(visit.profile, visit.user, to)
	case visitFreshCode:
		visit.signInsBack++
		visit.sentBack.origin, visit.sentBack.user, visit.sentBack.at = visit.origin, visit.user, time.Now()
		fallthrough
	case visitWindowPage:
		// Once the web view has heard the navigation stopped: it asks on the
		// main thread, where a call would otherwise go at once.
		go onMain(func() { window.SetURL(to) })
	}
	return goes
}

// visitOpensOnWeb opens an address of the visit's server asked for in a new
// window — a link meant for a new tab, window.open — in the browser, signed
// in, and says whether it was one.
func visitOpensOnWeb(parsed *url.URL) bool {
	visit.mu.Lock()
	on, origin, profile, user := visit.on, visit.origin, visit.profile, visit.user
	visit.mu.Unlock()
	if !on || originOf(parsed) != origin {
		return false
	}
	go openVisitPlaceOnWeb(profile, user, parsed.String())
	return true
}

// openVisitPlaceOnWeb opens an address of a server's in the browser, signed
// in as the account there, as a notice's page opens.
func openVisitPlaceOnWeb(profile, user, address string) {
	ctx, cancel := context.WithTimeout(context.Background(), noticeOpenWait)
	defer cancel()
	if page := signedInNoticePage(ctx, profile, user, address); page != "" {
		letBrowserTakeFront()
		_ = openInBrowser(page)
	}
}

// placeAsked takes a place the app has its window show while on a visit: a
// service of the visit's server as its account goes there at once; anything
// else takes the window back to its own page, which takes it (links.go),
// once the page holds nothing unsent. Says whether it was taken here.
func (v *serviceVisit) placeAsked(window *application.WebviewWindow, place *WindowPlace) bool {
	v.mu.Lock()
	on, origin, profile, user := v.on, v.origin, v.profile, v.user
	v.mu.Unlock()
	if !on {
		return false
	}
	if place != nil && place.Profile == profile && (place.User == "" || place.User == user) {
		if parsed, err := url.Parse(place.Path); err == nil && app.ServicePlace(parsed.Path) {
			onMain(func() { window.SetURL(origin + place.Path) })
			return true
		}
	}
	v.leave(window)
	return false
}

// linkWaitsForWindowPage has the window's own page come back on a visit for
// a link that came: it takes links, a service's page doesn't (links.go).
func linkWaitsForWindowPage(window *application.WebviewWindow) {
	if visit.visiting() {
		visit.leave(window)
	}
}

// serviceNotOpenedEvent tells the window's page the service it sent the
// window to didn't open: the server didn't answer.
const serviceNotOpenedEvent = "leafen:service-not-opened"

// failed ends a visit whose page never reached the server: the window stayed
// on its own page (address), which hears so, at its start screen — where
// the app opens it next (window_place.go).
func (v *serviceVisit) failed(window *application.WebviewWindow, address string) {
	parsed, err := url.Parse(address)
	if err != nil || !windowOwnPage(parsed) {
		return
	}
	windowPlace.keep(KeptWindowPlace{})
	onMain(func() { v.end(window) })
	application.Get().Event.Emit(serviceNotOpenedEvent, window.Name())
}
