//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The command search's own window: 755 wide and 700 high, frameless, over every app and every space,
// left out of Mission Control and the window cycle — on a Mac a panel that
// takes the keys without bringing the app forward. It holds the app's page
// at its search alone (web/src/lib/quickSearchWindow.ts), comes up in the
// middle of the screen under the pointer, within the room the screen leaves
// it (quick_search_place.go), and goes away when it loses the keys, when
// Esc closes its search or when a result opens, where a notice pressed opens
// its page (browser_open_desktop.go): in the app's window. It is made
// ahead, hidden, when it came up in the last ten days — a moment after the
// app starts (quick_search_ahead_desktop.go) — so the first
// press after a start shows it at once as every later one does
// (a window made at the press takes about a second); never used, or not for ten days, it is made the
// first time it is asked for. It is kept while command search is on and ends
// when it is turned off. Until its page has opened its search and drawn it
// it waits, at most 1.5 seconds, or 10 while its page goes, or may still have
// to go, to where the person is by now (Moves): to another server it loads
// again, as the app's own page does beside it, which took 3–7 s on the
// Windows VM. While its page has no search to open —
// nobody signed in on its server, the app's first start not done, its server
// not started (NoSearch) — a press brings the app's window forward instead,
// where that is done, till its page has opened its search.

const (
	quickSearchName           = "quick-search"
	quickSearchWidth          = 755
	quickSearchHeight         = 700
	quickSearchPath           = "/?leafen-quick-search=1"
	quickSearchHiddenEvent    = "leafen:quick-search-hidden"
	quickSearchAsksEvent      = "leafen:quick-search-asks"
	quickSearchShowFallback   = 1500 * time.Millisecond
	quickSearchMoveFallback   = 10 * time.Second
	quickSearchMadeAheadFor   = 10 * 24 * time.Hour
	commandSearchSettingsPart = "computer"
)

// quickSearchWindow is the window and where it stands; the main thread's.
// ready: its page has said its search is drawn (Ready) — on Windows, since
// the window last went away, its search held open meanwhile. searchless: its
// page has said it has no search to open (NoSearch), and not drawn one since.
// moving: its page is on its way to where the person is now (Moves). unsure:
// they may have gone elsewhere since it said it is ready (personMayHaveGone).
type quickSearchWindow struct {
	window     *application.WebviewWindow
	closing    *atomic.Bool
	shown      bool
	ready      bool
	waiting    bool
	searchless bool
	moving     bool
	unsure     bool
	asked      int
}

var quickSearch = &quickSearchWindow{}

func quickSearchOptions() application.WebviewWindowOptions {
	options := appWindowOptions(quickSearchPath)
	options.Name = quickSearchName
	options.Title = "Leafen - Command Search"
	options.Width, options.Height = quickSearchWidth, quickSearchHeight
	options.MinWidth, options.MaxWidth, options.MinHeight = quickSearchWidth, quickSearchWidth, quickSearchHeight
	options.Frameless = true
	options.Hidden = true
	options.AlwaysOnTop = true
	options.Mac.WindowClass = application.MacWindowClassPanel
	options.Mac.PanelPreferences = application.MacPanelPreferences{FloatingPanel: true, NonActivating: true}
	options.Mac.CollectionBehavior = application.MacWindowCollectionBehaviorMoveToActiveSpace |
		application.MacWindowCollectionBehaviorFullScreenAuxiliary |
		application.MacWindowCollectionBehaviorIgnoresCycle |
		application.MacWindowCollectionBehaviorTransient
	options.Windows.HiddenOnTaskbar = true
	return options
}

// make makes the window, hidden, its page loading.
func (q *quickSearchWindow) make() {
	window := makeQuickSearchWindow(quickSearchOptions())
	closing := &atomic.Bool{}
	q.window, q.closing, q.ready, q.searchless, q.moving = window, closing, false, false, false
	// Hidden until asked for, its page still opens its search meanwhile.
	keepPageRunning(window)
	routeNewWindows(window)
	window.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		onMain(func() { q.lostKeys(window) })
	})
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !appEnding() && !closing.Load() {
			event.Cancel()
			onMain(q.hide)
		}
	})
}

// follow makes the window ahead, hidden, when command search is on and the
// window came up in the last ten days, and ends it when command search is
// turned off; shownAt is when it last came up.
func (q *quickSearchWindow) follow(on bool, shownAt time.Time) {
	switch {
	case on && q.window == nil && !shownAt.IsZero() && time.Since(shownAt) <= quickSearchMadeAheadFor:
		q.make()
	case !on && q.window != nil:
		q.hide()
		window, closing := q.window, q.closing
		q.window, q.closing, q.ready, q.waiting, q.searchless = nil, nil, false, false, false
		q.asked++
		closing.Store(true)
		window.Close()
	}
}

// followCommandSearch has the window follow command search turned on or
// off, as the app starts and as the setting changes.
func followCommandSearch(on bool) {
	shownAt := quickSearchShownAt()
	onMain(func() { quickSearch.follow(on, shownAt) })
}

// quickSearchFile keeps when the window last came up, beside the app's
// settings.
func quickSearchFile() (string, error) {
	local, err := localDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(local), "quick-search.json"), nil
}

type quickSearchKept struct {
	ShownAt time.Time `json:"shownAt"`
}

// quickSearchShownAt is when the window last came up; zero if never.
func quickSearchShownAt() time.Time {
	var kept quickSearchKept
	if path, err := quickSearchFile(); err == nil {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &kept)
		}
	}
	return kept.ShownAt
}

// noteQuickSearchShown keeps that the window came up now.
func noteQuickSearchShown(at time.Time) {
	path, err := quickSearchFile()
	if err != nil {
		return
	}
	data, err := json.Marshal(quickSearchKept{ShownAt: at})
	if err != nil {
		return
	}
	temporary := path + ".tmp"
	if os.WriteFile(temporary, data, 0o600) == nil {
		_ = os.Rename(temporary, path)
	}
}

// toggle brings the window up, or takes it away when it is up.
func (q *quickSearchWindow) toggle() {
	if q.shown {
		q.hide()
		return
	}
	q.show()
}

func (q *quickSearchWindow) show() {
	// With no search to open the app's window comes forward instead (NoSearch):
	// before the app keeps a sign-in for any server — its first start, its
	// setup — at once, the window not waited for, whose page took 2 s to say
	// so on the Windows VM, shown empty meanwhile; it is made all the same,
	// hidden, its page starting anew as a sign-in is kept, so the first press
	// after shows it at once. After one, as its page says, which, told,
	// starts anew to see whether it has one by now.
	if !menuBarSignIns.any() {
		desktopBackground.Open()
		// Made after the app's window has come forward: making it holds the thread.
		onMain(func() {
			if q.window == nil && !appEnding() {
				q.make()
			}
		})
		return
	}
	if q.window == nil {
		q.make()
	}
	if q.searchless {
		desktopBackground.Open()
		application.Get().Event.Emit(openSearchEvent, q.window.Name())
		return
	}
	q.shown = true
	placeOnPointerScreen(q.window)
	if q.ready && !q.unsure {
		q.reveal()
		return
	}
	q.waiting = true
	if q.ready {
		// Its page says it is ready again, there: at once, or once it has gone.
		application.Get().Event.Emit(quickSearchAsksEvent, q.window.Name())
	}
	wait := quickSearchShowFallback
	if q.moving || q.unsure {
		wait = quickSearchMoveFallback
	}
	q.ready, q.unsure = false, false
	q.asked++
	asked := q.asked
	time.AfterFunc(wait, func() {
		onMain(func() {
			if q.waiting && q.asked == asked {
				q.reveal()
			}
		})
	})
}

// personMayHaveGone says the app's window shows another tab, account or
// workspace: the window's page, which hears of that by itself (Moves), is
// asked first at the next press, in case it hasn't by then. Pressed 0.3 s
// after a tab of another account was chosen, the search of the one before
// came up 4 of 8 times on the Windows VM.
func (q *quickSearchWindow) personMayHaveGone() { onMain(func() { q.unsure = true }) }

// reveal shows the window, the keys in its page, and tells its page, which
// opens its search anew, or, holding it open while hidden on Windows, reads
// again what an opening reads (web/src/lib/quickSearchWindow.ts).
func (q *quickSearchWindow) reveal() {
	q.waiting = false
	showQuickSearchWindow(q.window)
	application.Get().Event.Emit(openSearchEvent, q.window.Name())
	go noteQuickSearchShown(time.Now())
}

// lostKeys takes the window away as it loses the keys, while it is up and
// they are not in it again: what is heard of a window losing them comes
// after the fact, and the window hidden — Esc — loses them too, heard at
// times after a press that brings it back, which it then took away, or
// before it showed (the Windows VM, 2026-12-07: once in 10 presses 0–200
// ms after Esc).
func (q *quickSearchWindow) lostKeys(window *application.WebviewWindow) {
	if q.window != window || !q.shown || q.waiting || window.IsFocused() {
		return
	}
	q.hide()
}

func (q *quickSearchWindow) hide() {
	if q.window == nil || !q.shown {
		return
	}
	q.shown, q.waiting = false, false
	hideQuickSearchWindow(q.window)
	q.tellHidden()
}

// tellHidden tells its page the window is away: it closes its search, so it
// opens anew the next time — on Windows at once, held open while away
// (web/src/lib/quickSearchWindow.ts). Till that search has drawn again, and
// its page says so (Ready), the window waits to show, as for a page still
// opening: shown before, it came up with its ground alone till the search
// had drawn again (the Windows VM, 2026-12-07: 4 of 20 presses 0–200 ms
// after it went away, for 18–792 ms; 2 of 4 first presses as the window
// made ahead first said its search was open, for 41–46 ms).
func (q *quickSearchWindow) tellHidden() {
	if searchHeldWhileAway {
		q.ready = false
	}
	application.Get().Event.Emit(quickSearchHiddenEvent, q.window.Name())
}

// QuickSearch is what the command search window's page asks.
type QuickSearch struct{}

// Ready says its page has opened its search and drawn it — held open while
// the window is away (Windows), or not: a window waiting for it shows. A
// window made ahead closes that search again, so it opens anew when the
// window comes up, as it does each later time.
func (*QuickSearch) Ready(held bool) {
	onMain(func() {
		q := quickSearch
		if q.window == nil {
			return
		}
		q.ready, q.searchless, q.moving = true, false, false
		switch {
		case q.waiting:
			q.reveal()
		case !q.shown && !held:
			q.tellHidden()
		}
	})
}

// Moves says its page goes to where the person is in the app's window by now
// — another account, server or workspace — and whether it may: up, the
// window stays as it is, and its page asks again as it goes away. A press
// meanwhile waits for the search there (Ready), as for a page still opening:
// shown before, the window came up with the search of the place before.
func (*QuickSearch) Moves() bool {
	return application.InvokeSyncWithResult(func() bool {
		q := quickSearch
		if q.window == nil || (q.shown && !q.waiting) {
			return false
		}
		q.ready, q.moving = false, true
		return true
	})
}

// NoSearch says its page has no search to open: nobody is signed in on its
// server, the app's first start is not done, or its server did not start. A
// press waiting for it, the window up, and each press after till its search
// is drawn (Ready) bring the app's window forward instead, where one signs
// in or the start goes on: shown, the window stood empty over the app, Esc
// leaving it there, and stayed so after the sign-in till the app started
// again (the Windows VM, 2026-12-14, a tray press on the first start's
// language step). Its page starts anew as a sign-in is kept or another
// server opened (web/src/lib/quickSearchWindow.ts).
func (*QuickSearch) NoSearch() {
	onMain(func() {
		q := quickSearch
		if q.window == nil {
			return
		}
		q.ready, q.searchless, q.moving = false, true, false
		if q.shown {
			q.hide()
			desktopBackground.Open()
		}
	})
}

// Hide takes the window away (Esc, its search closed). Heard late, from a
// page still busy, it takes away no window a press since then waits for.
func (*QuickSearch) Hide() {
	onMain(func() {
		if !quickSearch.waiting {
			quickSearch.hide()
		}
	})
}

// Open opens the page a result names — its address on the search's server
// (profile) — as the search's account (user), where a notice's page opens
// (openNoticePage), and takes the window away.
func (*QuickSearch) Open(profile, user, address string) {
	onMain(quickSearch.hide)
	openNoticePage(profile, user, address)
}

// EditShortcut opens the app's preferences at the command search's key
// over its window's start screen, as the search's foot and the icon's menu
// ask.
func (*QuickSearch) EditShortcut() { openCommandSearchSettings() }

func openCommandSearchSettings() {
	window := desktopBackground.window
	onMain(func() {
		quickSearch.hide()
		if window == nil {
			return
		}
		showAppWindow(window)
		bringAppForward()
		application.Get().Event.Emit(openSettingsEvent, map[string]string{
			"window": window.Name(), "section": "servers", "part": commandSearchSettingsPart,
		})
	})
}
