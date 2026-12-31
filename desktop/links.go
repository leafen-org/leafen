package main

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Links into the app (docs/app-platform.md 17): a leafen: link another app
// opened, or a Leafen server's address the app was started with. Each waits
// here until the window takes it — the page may still be loading, or
// starting over on another server — and the window hears when one comes.
// The page decides where it leads; Android's page takes its links through
// the app's own messages (LeafenLinks.java). On a computer the window shows
// the link's place itself and comes forward as its page asks (Show); one its
// page says nothing about brings it forward too (linkAnsweredWithin).
//
// The places the app itself has the window show while it shows a service —
// a notice pressed in the menu bar, a command search's pick
// (service_window.go openInAppWindow) — wait and are taken the same way
// (TakePlaces).

// openLinkEvent tells the window a link is waiting.
const openLinkEvent = "leafen:open-link"

const (
	maxLinkLength  = 4096
	maxWaitingLink = 8
)

// A link the window's page says nothing about this long brings the window
// forward: the page isn't one that takes links now — still starting, or
// another server's sign-in it switched to for the link — and the person
// would otherwise see nothing come of it.
const linkAnsweredWithin = 5 * time.Second

// WindowPlace is a place of a server's the app has its window show: its path
// there, the profile of that server and the account it opens as ("" for the
// one used there last).
type WindowPlace struct {
	Profile string `json:"profile"`
	User    string `json:"user"`
	Path    string `json:"path"`
	// Pressed: the path is the sign-out's, and a press of "Log out" in one of the window's tabs leads to it
	// (window_tab_signs_out.go), so it isn't asked whether to.
	Pressed bool `json:"pressed,omitempty"`
	// SignsOut: that account signs out, everyone on the profile with none named, everyone in the app with no profile
	// either, as pressed in one of the window's tabs, Tab, which shows the path (Tabs.SignOut).
	SignsOut bool   `json:"signsOut,omitempty"`
	Tab      string `json:"tab,omitempty"`
}

// Links is what the window takes the app's links from.
type Links struct {
	mu      sync.Mutex
	waiting []string
	// places are the app's own places for the window; only the last is shown,
	// as the last thing the person pressed.
	places []WindowPlace
	// kept counts the links that came, answered those the window's page
	// showed itself (Show).
	kept, answered int
	// window is the app's window on a desktop, which comes forward for a link
	// only as said above.
	window *application.WebviewWindow
}

var links = &Links{}

// linkWanted says whether a link is one the window may open: a leafen: link
// or a web address, not too long.
func linkWanted(link string) bool {
	if link == "" || len(link) > maxLinkLength {
		return false
	}
	parsed, err := url.Parse(link)
	if err != nil {
		return false
	}
	switch parsed.Scheme {
	case "leafen":
		return true
	case "https", "http":
		return parsed.Host != ""
	}
	return false
}

// opened keeps a link the system handed the app and tells the window; on a
// computer one that names its address opens in a tab of the window instead
// (links_on_web_desktop.go).
func (l *Links) opened(link string) {
	link = strings.TrimSpace(link)
	if !linkWanted(link) || linkOpensOnWeb(link) {
		return
	}
	l.mu.Lock()
	if len(l.waiting) >= maxWaitingLink {
		l.waiting = l.waiting[1:]
	}
	l.waiting = append(l.waiting, link)
	l.kept++
	kept := l.kept
	window := l.window
	l.mu.Unlock()
	if window != nil {
		time.AfterFunc(linkAnsweredWithin, func() { l.showUnanswered(kept) })
	}
	if app := application.Get(); app != nil {
		app.Event.Emit(openLinkEvent)
	}
}

// openPlace has the window show a place, brought forward, and says whether
// there is a window to.
func (l *Links) openPlace(place WindowPlace) bool {
	window := l.appWindow()
	if window == nil {
		return false
	}
	l.mu.Lock()
	l.places = append(l.places, place)
	if len(l.places) > maxWaitingLink {
		l.places = l.places[1:]
	}
	l.mu.Unlock()
	showWindowForLink(window)
	if app := application.Get(); app != nil {
		app.Event.Emit(openLinkEvent)
	}
	return true
}

// appWindow is the app's window on a computer, nil before it is made.
func (l *Links) appWindow() *application.WebviewWindow {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.window
}

// anotherWindowAsks says whether a call comes from a page opened in a window
// of its own (new_window.go) or the command search's, not the app's window;
// under mu.
func (l *Links) anotherWindowAsks(ctx context.Context) bool {
	caller, ok := ctx.Value(application.WindowKey).(application.Window)
	return ok && l.window != nil && caller.ID() != l.window.ID()
}

// TakePlaces gives the window the places the app has it show, oldest first,
// each once.
func (l *Links) TakePlaces(ctx context.Context) []WindowPlace {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.places == nil || l.anotherWindowAsks(ctx) {
		return []WindowPlace{}
	}
	taken := l.places
	l.places = nil
	return taken
}

// Take gives the window the links that came, oldest first, each once — the
// app's window alone.
func (l *Links) Take(ctx context.Context) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.anotherWindowAsks(ctx) {
		return []string{}
	}
	taken := l.waiting
	l.waiting = nil
	if taken == nil {
		return []string{}
	}
	return taken
}

// Show brings the app's window forward for a link its page took that shows
// there.
func (l *Links) Show() {
	l.mu.Lock()
	l.answered = l.kept
	window := l.window
	l.mu.Unlock()
	if window != nil {
		showWindowForLink(window)
	}
}

// showUnanswered brings the window forward for the links up to kept when its
// page said nothing about them.
func (l *Links) showUnanswered(kept int) {
	l.mu.Lock()
	unanswered := l.answered < kept
	if unanswered {
		l.answered = kept
	}
	window := l.window
	l.mu.Unlock()
	if unanswered && window != nil {
		showWindowForLink(window)
	}
}

// launchedWithLink keeps the link the system started the app with, or
// handed it while running: on macOS as an Apple event, on Windows as the
// one argument.
func launchedWithLink(event *application.ApplicationEvent) {
	// One opened as the app ends starts the app again once it has ended,
	// the link left behind (app_start_again.go).
	if startAgainOnceEnded(nil) {
		return
	}
	links.opened(event.Context().URL())
}
