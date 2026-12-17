//go:build (darwin && !ios) || windows

package main

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// What the app does when one of its windows asks for a new window or tab —
// a link meant for a new tab, window.open, a ⌘-pressed link — so: an
// address outside the app (a site, mail, a phone number) opens with the
// computer's own browser or app, and one of the app's own pages opens in the
// browser, signed in, as the asking window's page opens it there
// (web/src/lib/newWindowRequests.ts). A window the page fills itself (a
// file's preview, a sign-in it then points elsewhere) is a plain window of
// the app, as a browser's pop-up. Anything else opens nothing.
//
// The rule is this file's alone. Requests reach it from the window's own page
// (WindowOpener, web/src/lib/newWindowRequests.ts) and from the web view
// itself, which hears every new-window request in the window's frames: WebKit
// on macOS (new_window_darwin.go), which also hears every pressed link, and
// every frame moving the whole page, to an address the window can't show, and
// WebView2 on Windows (new_window_windows.go). Both also hear the app's page
// going elsewhere by itself (pageLeavesApp). Wails gives neither of these
// hooks, so the app sets them on the window itself.

// newWindowKind is what an address asked for in a new window is. The values
// are also new_window_darwin.m's.
type newWindowKind int

const (
	newWindowRefused newWindowKind = iota
	newWindowOutside
	newWindowAppPage
	newWindowPageMade
)

// newWindowKindOf says what an address is: the app's own page is at the
// packaged client's origin (web/src/lib/packagedOrigins.ts), a custom scheme
// on macOS and a reserved host name on Windows.
func newWindowKindOf(address string) (newWindowKind, *url.URL) {
	address = strings.TrimSpace(address)
	if address == "" || address == "about:blank" {
		return newWindowPageMade, nil
	}
	if len(address) > maxLinkLength {
		return newWindowRefused, nil
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return newWindowRefused, nil
	}
	web := parsed.Scheme == "http" || parsed.Scheme == "https"
	switch {
	case parsed.Scheme == "wails", web && strings.EqualFold(parsed.Hostname(), "wails.localhost"):
		return newWindowAppPage, parsed
	case web && parsed.Host != "":
		return newWindowOutside, parsed
	case (parsed.Scheme == "mailto" || parsed.Scheme == "tel") && parsed.Opaque != "":
		return newWindowOutside, parsed
	case parsed.Scheme == "about" || parsed.Scheme == "blob":
		return newWindowPageMade, parsed
	}
	return newWindowRefused, nil
}

// pageLeavesApp says whether one of the app's own pages going to an address
// by itself — its script (a form's "open as a full page"), a form it sends,
// the window going back or forward — leaves the app: an address outside it,
// which then opens by the rule (openNewWindow) while the window keeps its
// page, as a pressed link's does. Going back to the last visit's service
// doesn't: the window follows the page there (visitResumes). Neither does a
// redirect, nor a page already outside the app, which the shells leave out.
func pageLeavesApp(address string) bool {
	kind, _ := newWindowKindOf(address)
	return kind == newWindowOutside && !visitResumes(address)
}

// openInBrowserEvent asks a window's page to open one of the app's pages in
// the browser, signed in as the page is (web/src/lib/newWindowRequests.ts).
const openInBrowserEvent = "leafen:open-in-browser"

// openNewWindow opens an address outside the app or one of its pages as the
// rule says, the one asked from the window from (else the app's window).
func openNewWindow(address string, from application.Window) error {
	kind, parsed := newWindowKindOf(address)
	switch kind {
	case newWindowOutside:
		// A place of the server a visit shows opens signed in (service_visit.go).
		if visitOpensOnWeb(parsed) {
			return nil
		}
		return application.Get().Browser.OpenURL(parsed.String())
	case newWindowAppPage:
		openAppPage(appPagePath(parsed), from)
		return nil
	}
	return errors.New("only a site, mail, a phone number or one of the app's pages opens in a new window")
}

// openAppPage has a window's page open one of the app's pages in the
// browser: the asking window's, else the app's window.
func openAppPage(path string, from application.Window) {
	if from == nil {
		if window := links.window; window != nil {
			from = window
		}
	}
	if from == nil {
		return
	}
	application.Get().Event.Emit(openInBrowserEvent, map[string]string{"window": from.Name(), "path": path})
}

// appPagePath is the path in the app of one of its pages' addresses.
func appPagePath(parsed *url.URL) string {
	page := url.URL{Path: parsed.Path, RawPath: parsed.RawPath, RawQuery: parsed.RawQuery, Fragment: parsed.Fragment}
	if page.Path == "" {
		page.Path = "/"
	}
	return page.String()
}

// WindowOpener is what the window's page asks to open in a new window.
type WindowOpener struct{}

// Open opens an address in a new window as the app's rule says
// (web/src/lib/newWindowRequests.ts).
func (*WindowOpener) Open(ctx context.Context, address string) error {
	from, _ := ctx.Value(application.WindowKey).(application.Window)
	return openNewWindow(address, from)
}

// anotherWindowOpen says whether an app window other than this one is open:
// on screen, behind others or minimized, not hidden.
func anotherWindowOpen(window application.Window) bool {
	app := application.Get()
	if app == nil {
		return false
	}
	for _, other := range app.Window.GetAll() {
		if other.ID() != window.ID() && windowOpen(other) {
			return true
		}
	}
	return false
}
