//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
)

// The app's window opens where it was when the app last ended: the page of
// the pages it showed, or the service beside them it was on (the messenger,
// the drive, the office, an installed app), on that server and as that
// account. It opens on its start screen instead where it showed that last,
// or a server's own page (its management, the account), a sign-in or
// nothing yet; where the person chose the pages to open on the web as the app
// starts (pages_at_launch.go), which its start screen does; and in a first
// start. The window's page checks the place as it comes up there — still
// its server and its account, the service still running there — and goes
// to its start screen where it isn't (web/src/lib/serviceWindow.ts).
//
// Where the window is is kept beside the app's data (windowPlaceFile): its
// page says where it is as it moves (KeepPlace); on a visit to a service
// (service_visit.go) the app keeps the visit's place itself — as the window
// goes there, as it goes to another place of the service, and as the app
// ends, the service's own page having moved meanwhile without the window
// loading anything.

// windowPlaceFile keeps where the window was.
const windowPlaceFile = "window-place.json"

// KeptWindowPlace is where the window was: a place's path on a server, that
// server's name in the window's page (its address, or the app's own name for
// the server it runs itself, whose port may change), the profile the page
// keeps it under and the account there.
type KeptWindowPlace struct {
	Profile string `json:"profile"`
	Server  string `json:"server"`
	User    string `json:"user"`
	Path    string `json:"path"`
}

// opens says whether the window opens at the place: a whole place of a
// server's, other than its start screen, for an account there.
func (place KeptWindowPlace) opens() bool {
	if place.Profile == "" || place.Server == "" || place.User == "" || len(place.Path) > maxLinkLength ||
		!strings.HasPrefix(place.Path, "/") || strings.HasPrefix(place.Path, "//") {
		return false
	}
	parsed, err := url.Parse(place.Path)
	return err == nil && parsed.Scheme == "" && parsed.Host == "" && parsed.Path != "/"
}

// windowPlaces keeps where the window is, and where it opened.
type windowPlaces struct {
	mu   sync.Mutex
	kept KeptWindowPlace
	// who is the server and the account of the place kept last.
	who KeptWindowPlace
	// started is the place this run's window opened at, until its page takes
	// it (TakeStartPlace).
	started *KeptWindowPlace
}

var windowPlace = &windowPlaces{}

// readKeptWindowPlace reads where the window was; none where nothing says.
func readKeptWindowPlace() KeptWindowPlace {
	place := KeptWindowPlace{}
	path, err := besideData(windowPlaceFile)
	if err != nil {
		return place
	}
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &place) != nil {
		return KeptWindowPlace{}
	}
	return place
}

// keep keeps where the window is now; none for its start screen.
func (places *windowPlaces) keep(place KeptWindowPlace) {
	if !place.opens() {
		place = KeptWindowPlace{}
	}
	places.mu.Lock()
	defer places.mu.Unlock()
	if place.opens() {
		places.who = KeptWindowPlace{Profile: place.Profile, Server: place.Server, User: place.User}
	}
	if places.kept == place {
		return
	}
	places.kept = place
	path, err := besideData(windowPlaceFile)
	if err != nil {
		return
	}
	data, err := json.Marshal(place)
	if err != nil {
		return
	}
	temporary := path + ".tmp"
	if os.WriteFile(temporary, data, 0o600) == nil {
		_ = os.Rename(temporary, path)
	}
}

// windowStartPath is the path the app's window opens at: where it was when
// the app last ended, where it opens there (restores), else its start
// screen.
func windowStartPath(restores bool) string {
	place := readKeptWindowPlace()
	windowPlace.mu.Lock()
	defer windowPlace.mu.Unlock()
	if place.opens() {
		windowPlace.kept = place
	}
	if !restores || !place.opens() {
		return "/"
	}
	windowPlace.started = &place
	return place.Path
}

// KeepPlace keeps where the window's page is, as it says: a place of the
// pages on its server, or none for its start screen and the screens it
// doesn't open at again. A visit's place is the app's own (keepVisitPlace).
func (*ServiceBar) KeepPlace(ctx context.Context, place KeptWindowPlace) {
	if serviceWindowCalling(ctx) == nil || visit.visiting() {
		return
	}
	windowPlace.keep(place)
}

// TakeStartPlace gives the window's page, once, the place the window opened
// at as the app started — where it was when the app last ended — for the page
// to check as it comes up there; nil where it opened on its start screen.
func (*ServiceBar) TakeStartPlace(ctx context.Context) *KeptWindowPlace {
	if serviceWindowCalling(ctx) == nil {
		return nil
	}
	windowPlace.mu.Lock()
	defer windowPlace.mu.Unlock()
	started := windowPlace.started
	windowPlace.started = nil
	return started
}

// keepVisitPlace keeps a place of the visit's service, at path on its
// server, as where the window is.
func keepVisitPlace(path string) {
	visit.mu.Lock()
	place := KeptWindowPlace{Profile: visit.profile, Server: visit.server, User: visit.user, Path: path}
	visit.mu.Unlock()
	windowPlace.keep(place)
}

// keepVisitAddress keeps the address the window shows on a visit, where it
// is a place of the visit's service on its server.
func keepVisitAddress(address string) {
	parsed, err := url.Parse(address)
	if err != nil || !visit.visiting() {
		return
	}
	visit.mu.Lock()
	ours := visit.origin != "" && originOf(parsed) == visit.origin
	visit.mu.Unlock()
	if !ours || !app.ServicePlace(parsed.Path) {
		return
	}
	path := parsed.RequestURI()
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	keepVisitPlace(path)
}

// backOnOwnPage keeps where the window is as a visit ends on its own page at
// an address: back on its start screen, none; on a place of the pages — a
// page the window went back to as it was left, which says nothing anew — that
// place, on the server and as the account kept last. A service's place, from
// which the page sends the window on again, stays as the visit kept it; the
// page says where it is as it comes up anew.
func (places *windowPlaces) backOnOwnPage(parsed *url.URL) {
	if parsed.Path == "/" || parsed.Path == "" {
		places.keep(KeptWindowPlace{})
		return
	}
	if app.ServicePlace(parsed.Path) {
		return
	}
	path := parsed.RequestURI()
	if parsed.Fragment != "" {
		path += "#" + parsed.EscapedFragment()
	}
	places.mu.Lock()
	who := places.who
	places.mu.Unlock()
	places.keep(KeptWindowPlace{Profile: who.Profile, Server: who.Server, User: who.User, Path: path})
}

// keepPlaceAsAppEnds keeps where the window is as the app ends, before its
// page goes: on a visit, the service's page may have moved within itself
// without the window loading anything (app_leave.go).
func keepPlaceAsAppEnds(window *application.WebviewWindow) {
	if window != nil && visit.visiting() {
		keepVisitAddress(pageAddress(window))
	}
}
