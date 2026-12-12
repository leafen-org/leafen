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
// the app's own messages (LeafenLinks.java). On a computer the window, which
// draws no pages, hands most to the browser and stays where it is, behind
// or hidden: the browser comes forward with the page. It comes forward
// itself only for a link that shows in it — as its page asks (Show) — or
// one its page says nothing about (linkAnsweredWithin).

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

// Links is what the window takes the app's links from.
type Links struct {
	mu      sync.Mutex
	waiting []string
	// kept counts the links that came, answered those the window's page said
	// it handed the browser or showed itself (Handed, Show).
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

// opened keeps a link the system handed the app and tells the window.
func (l *Links) opened(link string) {
	link = strings.TrimSpace(link)
	if !linkWanted(link) {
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

// Take gives the window the links that came, oldest first, each once — the
// app's window, and not a page opened in a window of its own
// (new_window.go) nor the command search's. On a computer the window's start
// screen opens each in the browser.
func (l *Links) Take(ctx context.Context) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	taker := l.window
	if caller, ok := ctx.Value(application.WindowKey).(application.Window); ok && taker != nil && caller.ID() != taker.ID() {
		return []string{}
	}
	taken := l.waiting
	l.waiting = nil
	if taken == nil {
		return []string{}
	}
	return taken
}

// Handed is the window's page saying the links it took went to the
// browser: the window stays where it is.
func (l *Links) Handed() {
	l.mu.Lock()
	l.answered = l.kept
	l.mu.Unlock()
}

// Show brings the app's window forward for a link its page took that shows
// there: a sign-in, a server to confirm, a place the start screen doesn't
// hand the browser, a page the browser couldn't open.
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
