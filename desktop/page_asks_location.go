//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"net/url"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The device's location for a page of a server's. Its own page asks the
// person for each installed app there (platform-web/src/location.ts), and
// keeps what they said at their own screen. On the server this app runs that
// page is this very app's, and its word is taken (installedAppPage). Of
// another server the app takes no word that they said yes: it asks them
// itself, once for each server, naming it, over its window, as a browser asks
// for a site. A yes stands while the app runs, for
// every page of that server; a no for the page that asked, and one opened
// later asks again (a Mac's and Linux's WebKit keeps it so, and
// page_asks_windows.go for Windows). The desktop then gives the location or
// not, by its own settings, as it does for the app's own page.

// pageLocations is what the person said, by the server's address, and who
// waits for what they say now.
var pageLocations = struct {
	mu     sync.Mutex
	given  map[string]bool
	asking map[string][]func(yes bool)
}{given: map[string]bool{}, asking: map[string][]func(yes bool){}}

// askForLocation has the person say whether the server at a page's address
// may have the location, and answers once with what they said: at once where
// they said yes before. In a window out of sight — the app opened at login —
// the question waits till they come to it.
func askForLocation(address string, answer func(yes bool)) {
	site := siteOf(address)
	pageLocations.mu.Lock()
	if pageLocations.given[site] {
		pageLocations.mu.Unlock()
		answer(true)
		return
	}
	waiting, asked := pageLocations.asking[site]
	pageLocations.asking[site] = append(waiting, answer)
	pageLocations.mu.Unlock()
	if asked {
		return
	}
	go func() {
		yes := false
		if window := links.appWindow(); window != nil {
			waitTillSeen(window)
			words := currentWords()
			yes = askOverWindow(window, TabAsk{Title: words.say("page.useLocation", "site", pageSite(words, address)),
				Yes: words.say("page.allow"), No: words.say("page.dontAllow")})
		}
		pageLocations.mu.Lock()
		if yes {
			pageLocations.given[site] = true
		}
		answers := pageLocations.asking[site]
		delete(pageLocations.asking, site)
		pageLocations.mu.Unlock()
		for _, answer := range answers {
			answer(yes)
		}
	}()
}

// installedAppPage says whether an address is Leafen's page around an
// installed app on some server: /a/<app>/ with the places under it, and the
// page the drive opens a file with an app at. What else comes from an app
// there — its screen's files, its endpoints' pages — is its own code, which no
// one was asked about: opened as a page of its own it has no origin, but
// WebView2 names the server for it all the same.
func installedAppPage(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil || originOf(parsed) == "" {
		return false
	}
	under, ok := strings.CutPrefix(parsed.Path, "/a/")
	if !ok {
		return false
	}
	name, place, ok := strings.Cut(under, "/")
	return ok && name != "" && !strings.HasPrefix(name, "_") &&
		(place == "_/drive" || place != "_" && !strings.HasPrefix(place, "_/"))
}

// waitTillSeen returns once the window is on the screen.
func waitTillSeen(window *application.WebviewWindow) {
	came := make(chan struct{}, 1)
	stop := window.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) {
		select {
		case came <- struct{}{}:
		default:
		}
	})
	defer stop()
	if !window.IsVisible() || window.IsMinimised() {
		<-came
	}
}

// siteOf is the site of the page at an address, as an origin; "" for none.
func siteOf(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return originOf(parsed)
}

// pageSite names the site of the page at an address as the person knows it:
// its host, with the port where it has one; the app's own pages are the app's.
func pageSite(words shellWords, address string) string {
	if ownPageAddress(address) {
		return words.say("appName")
	}
	if parsed, err := url.Parse(address); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return address
}
