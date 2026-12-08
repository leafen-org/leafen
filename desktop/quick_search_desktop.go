//go:build (darwin && !ios) || windows

package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The command search's own window, as Notion's app's (QuickSearchController,
// 7.43.0): 755 wide and 700 high, frameless, over every app and every space,
// left out of Mission Control and the window cycle — on a Mac a panel that
// takes the keys without bringing the app forward. It holds the app's page
// at its search alone (web/src/lib/quickSearchWindow.ts), comes up in the
// middle of the screen under the pointer, within the room the screen leaves
// it (quick_search_place.go), and goes away when it loses the keys, when
// Esc closes its search or when a result opens — in a tab of the app's
// window in front, the one already showing that page if there is one, the
// app brought forward. As Notion's (shouldDeferInitialization, 7.44.1)
// it is made ahead, hidden, when it came up in the last ten days — once the
// app's first screen is drawn (quick_search_ahead_desktop.go) — so the first
// press after a start shows it at once as every later one does
// (Notion's app: about 0.13 s, against 1.1 s for a window made at the press,
// measured 2026-12-07); never used, or not for ten days, it is made the
// first time it is asked for. It is kept while command search is on and ends
// when it is turned off. Until its page has opened its search and drawn it
// it waits, at most 1.5 seconds, as Notion's.

const (
	quickSearchName           = "quick-search"
	quickSearchWidth          = 755
	quickSearchHeight         = 700
	quickSearchPath           = "/?leafen-quick-search=1"
	quickSearchHiddenEvent    = "leafen:quick-search-hidden"
	quickSearchShowFallback   = 1500 * time.Millisecond
	quickSearchMadeAheadFor   = 10 * 24 * time.Hour
	commandSearchSettingsPart = "computer"
)

// quickSearchWindow is the window and where it stands; the main thread's.
// ready: its page has said its search is drawn (Ready) — on Windows, since
// the window last went away, its search held open meanwhile.
type quickSearchWindow struct {
	window  *application.WebviewWindow
	closing *atomic.Bool
	shown   bool
	ready   bool
	waiting bool
	asked   int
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
	q.window, q.closing, q.ready = window, closing, false
	// Hidden until asked for, its page still opens its search meanwhile.
	keepPageRunning(window)
	routeNewWindows(window)
	window.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		onMain(func() { q.lostKeys(window) })
	})
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !tabsQuitting.Load() && !closing.Load() {
			event.Cancel()
			onMain(q.hide)
		}
	})
}

// follow makes the window ahead, hidden, when command search is on and the
// window came up in the last ten days, and ends it when command search is
// turned off (Notion's updateAppState); shownAt is when it last came up.
func (q *quickSearchWindow) follow(on bool, shownAt time.Time) {
	switch {
	case on && q.window == nil && !shownAt.IsZero() && time.Since(shownAt) <= quickSearchMadeAheadFor:
		q.make()
	case !on && q.window != nil:
		q.hide()
		window, closing := q.window, q.closing
		q.window, q.closing, q.ready, q.waiting = nil, nil, false, false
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
// settings (Notion's quickSearchLastOpenedTimestamp).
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
	if q.window == nil {
		q.make()
	}
	q.shown = true
	placeOnPointerScreen(q.window)
	if q.ready {
		q.reveal()
		return
	}
	q.waiting = true
	q.asked++
	asked := q.asked
	time.AfterFunc(quickSearchShowFallback, func() {
		onMain(func() {
			if q.waiting && q.asked == asked {
				q.reveal()
			}
		})
	})
}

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

// openPage opens one of the app's pages a result named: in the tab of the
// window in front already showing it, else in a new tab at the end of that
// window, shown; the app comes forward (Notion's
// openURLOptionallySurfacingExistingTab).
func (q *quickSearchWindow) openPage(path string) {
	q.hide()
	frame, _ := desktopTabs.front()
	if frame == nil {
		desktopTabs.newFrame(&savedFrame{Tabs: []savedTab{{Path: path}}}, true)
		bringAppForward()
		return
	}
	if tab := tabShowing(frame, path); tab != nil {
		desktopTabs.selectTab(frame, tab)
	} else {
		desktopTabs.openTab(frame, path, nil, true, true)
	}
	if frame.adopted {
		frame.window.Show()
		desktopTabs.focusFrame(frame)
	} else {
		frame.showOnceAdopted()
	}
	bringAppForward()
}

// tabShowing is the frame's tab showing the page at path, for a path that
// names a page alone (no row, block or view in it).
func tabShowing(frame *tabFrame, path string) *appTab {
	if strings.ContainsAny(path, "?#") {
		return nil
	}
	for _, tab := range frame.section.tabs {
		if tab.path == path {
			return tab
		}
	}
	return nil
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
		q.ready = true
		switch {
		case q.waiting:
			q.reveal()
		case !q.shown && !held:
			q.tellHidden()
		}
	})
}

// Hide takes the window away (Esc, its search closed).
func (*QuickSearch) Hide() { onMain(quickSearch.hide) }

// Open opens one of the app's pages a result names, as openPage says.
func (*QuickSearch) Open(address string) {
	kind, parsed := newWindowKindOf(address)
	if kind != newWindowAppPage {
		if strings.HasPrefix(address, "/") {
			parsed, _ = url.Parse(address)
		} else {
			return
		}
	}
	path := appPagePath(parsed)
	onMain(func() { quickSearch.openPage(path) })
}

// EditShortcut opens 설정 › 이 컴퓨터 at the command search's key in the
// window in front, as the search's foot and the icon's menu ask (Notion's
// quick-search-open-shortcut-settings, openUserSettings).
func (*QuickSearch) EditShortcut() { openCommandSearchSettings() }

func openCommandSearchSettings() {
	onMain(func() {
		quickSearch.hide()
		frame, tab := desktopTabs.front()
		if frame == nil {
			desktopTabs.newFrame(&savedFrame{Tabs: []savedTab{{Path: "/"}}}, true)
			bringAppForward()
			return
		}
		if frame.adopted {
			frame.window.Show()
			desktopTabs.focusFrame(frame)
		}
		bringAppForward()
		if tab != nil && tab.window != nil {
			application.Get().Event.Emit(openSettingsEvent, map[string]string{
				"window": tab.window.Name(), "section": "servers", "part": commandSearchSettingsPart,
			})
		}
	})
}
