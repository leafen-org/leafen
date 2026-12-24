//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
)

// The app's window has tabs: the pages, every service beside them and every
// app installed in one row, each awake tab a web view of its own. The window
// has three kinds of web view:
//
//   - the row's, across the window's top, where its title bar would be: a
//     small page of the app's own (web/window-tabs.html) that draws the tabs
//     and holds them — which there are, their order, which is pinned or rests
//     (web/src/lib/windowTabs) —, so it stays as the page under it loads again
//     for another server or account;
//   - the window's own page (Wails' web view), under the row: the start
//     screen, the sign-in, a first setup;
//   - each awake tab's, over the window's own page under the row, the one
//     shown alone seen; none is seen on the start screen's tab.
//
// The app holds the web views, the row says which. So:
//
//   - the row asks the window through Tabs, below, and hears from it by the
//     events under it; there is no other way between them;
//   - what a system does its own way — making a web view, showing it, reading
//     its memory, the system's own menu — is the functions of
//     window_tabs_<system>.go, and what a web view tells comes to the
//     functions of window_tab_hears.go;
//   - a tab's page is the app's own (the pages' screens, with the window's
//     sign-in and its unsent changes) or a server's (a service, an app, the
//     pages of a server the window isn't on), signed in there as its account
//     by a device code the app makes (window_tab_goes.go);
//   - only the app's own pages reach the app: a server's page in a tab has no
//     way to the row, to another tab or to what the app does
//     (app_runtime_guard.go);
//   - a tab that rests or closes goes as a browser's closed tab does, so its
//     page writes down what it hasn't sent (window_tab_leaves.go).

// Tabs is what the row asks of the window.
type Tabs struct{}

// tabOpening is what a system makes a tab's web view with.
type tabOpening struct {
	id string
	// address is the one it loads, and own whether that is one of the app's
	// own pages, whose runtime answers it.
	address string
	own     bool
	// first is a script for the first page alone, before any of the page's
	// own, "" for none.
	first string
	// empty has it show an empty page of the app's own making, as if it had come from its address, where nothing is asked
	// (window_tab_carries.go).
	empty bool
	// store is where its pages keep what they keep, "" for the window's own store (window_tab_stores.go). It is the web
	// view's for good.
	store string
}

// openTab is a tab whose web view is there.
type openTab struct {
	place TabPlace
	// origin is the server its place is on, and at the address its page is at, wherever that is.
	origin, at string
	says       TabSays
	// signInsBack counts the server's sign-in screens its page was sent back
	// from for a fresh code (window_tab_goes.go).
	signInsBack int
	// made closes once its web view is there, or couldn't be made.
	made chan struct{}
	// failed: its server didn't answer, and a page of the app's own says so in its place (tabFailed).
	failed bool
	// pressedAt is when the person last pressed in its page itself, not in a frame of it (tabHeard); zero once a late
	// opening took it.
	pressedAt time.Time
	// through: its page is one it only passes through, a device code's or a sign-in's, whose name isn't the tab's.
	through bool
	// away: a sign-in of its server's took its page to another site.
	away bool
	// unseen: it is no tab of the row's, but a page never shown that is asked of the sign-ins there (signInsAt).
	unseen bool
	// leads is where an unseen page of a server's earlier address goes on to by itself, held till arrives lets it to that
	// server's address now, which closes arrived as it comes through (window_tab_carries.go).
	leads   chan string
	arrives string
	arrived chan struct{}
	// rest waits for the page's answer to the ask of that number.
	asked int
	rest  chan string
	// leaving is there as its page goes (window_tab_leaves.go), and closes once its web view is let go of; loaded waits
	// meanwhile for the blank page in the page's place.
	leaving, loaded chan struct{}
}

// windowTabs is the window's tabs' web views.
type windowTabs struct {
	mu    sync.Mutex
	open  map[string]*openTab
	shown string
	// started says the row asked for its start; what was asked to open before waits for it.
	started bool
	waiting []TabOpen
	// signIns is the script that looks at the sign-ins a server's address keeps, a function, as the row gave it.
	signIns string
	// written is the script that takes an account's writing from one address of a server's to another, a function too.
	written string
}

var tabs = &windowTabs{open: map[string]*openTab{}}

var errNoTabs = errors.New("only the app's window's own page has tabs")

// tabsWindow is the app's window where its own page asks and the window has tabs.
func tabsWindow(ctx context.Context) (*application.WebviewWindow, error) {
	if window := serviceWindowCalling(ctx); windowHasTabs && window != nil {
		return window, nil
	}
	return nil, errNoTabs
}

// Has says whether this computer's window has tabs.
func (*Tabs) Has() bool { return windowHasTabs }

// Start gives the row what it starts from; the servers and what was asked to
// open meanwhile are told to it, before this answer or after: its page hears
// from its first moment (web/src/lib/windowTabs/windowSide.ts). signIns is the
// row's script for the sign-ins a server's address keeps (signInsAt), written
// its script for what an account wrote there (window_tab_carries.go).
func (*Tabs) Start(ctx context.Context, signIns, written string) (TabsStart, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return TabsStart{}, err
	}
	start := TabsStart{Kept: readKeptTabs(), Live: []TabSays{}, Keys: tabKeyWords, Memory: computerMemory()}
	start.Home, _ = homeGroundSaid.Load().(string)
	application.InvokeSync(func() { start.TabsRoom = tabsRoom(window) })
	tabs.mu.Lock()
	for _, tab := range tabs.open {
		if !tab.unseen {
			start.Live = append(start.Live, tab.says)
		}
	}
	waiting := tabs.waiting
	tabs.started, tabs.waiting, tabs.signIns, tabs.written = true, nil, signIns, written
	tabs.mu.Unlock()
	followTabMemory(window)
	go func() {
		tabStores.removeGoing(window)
		startTabsServers(waiting)
	}()
	return start, nil
}

// TabShown says how a tab came to be shown: InBrowser, its place opened in
// this computer's browser instead, which keeps one account of a server in the
// window (window_tab_stores.go).
type TabShown struct {
	InBrowser bool `json:"inBrowser"`
}

// Show shows a tab, its web view made where there is none; "" for its id
// shows none, the window's own page seen: the start screen.
func (*Tabs) Show(ctx context.Context, place TabPlace) (TabShown, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return TabShown{}, err
	}
	err = tabs.showPlace(ctx, window, place)
	if errors.Is(err, errOpensInBrowser) {
		go openVisitPlaceOnWeb(place.Profile, place.User, place.Address)
		tellPages(tabInBrowserEvent, place.Address)
		return TabShown{InBrowser: true}, nil
	}
	return TabShown{}, err
}

// tabInBrowserEvent tells the app's own pages that a place opened in the
// browser instead of a tab, for the start screen to say why.
const tabInBrowserEvent = "leafen:tab-in-browser"

// showPlace does so.
func (t *windowTabs) showPlace(ctx context.Context, window *application.WebviewWindow, place TabPlace) error {
	if place.ID == "" {
		tabs.show(window, "")
		return nil
	}
	tabs.mu.Lock()
	tab, there := tabs.open[place.ID]
	failed := there && tab.failed
	var leaving chan struct{}
	if there {
		leaving = tab.leaving
	}
	tabs.shown = place.ID
	tabs.mu.Unlock()
	if there && !failed && leaving == nil {
		// Asked for twice at once, it is made the once.
		<-tab.made
		if tabs.isShown(place.ID) {
			tabs.show(window, place.ID)
		}
		return nil
	}
	// Till it has a page, the window's ground is seen in its place, not the tab before it.
	ground := time.AfterFunc(tabGroundAfter, func() {
		onMain(func() {
			if tabs.isShown(place.ID) {
				showTabView(window, place.ID)
			}
		})
	})
	defer ground.Stop()
	if leaving != nil {
		// Pressed as it went to rest, it opens anew once that page has written down what it holds.
		<-leaving
	} else if failed {
		tabs.forget(place.ID)
		application.InvokeSync(func() { removeTabView(window, place.ID) })
	}
	if err := tabs.make(ctx, window, place); err != nil {
		return err
	}
	if tabs.isShown(place.ID) {
		tabs.show(window, place.ID)
	}
	return nil
}

// tabGroundAfter is how long a tab being opened leaves what was shown before it in sight.
const tabGroundAfter = 150 * time.Millisecond

// Go takes a tab to another address of its server's: another view of its
// place, or the line a link goes to.
func (*Tabs) Go(ctx context.Context, place TabPlace) error {
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	place.Address = addressNow(place.Profile, place.Address)
	address, origin, err := tabAddress(place)
	if err != nil {
		return err
	}
	tabs.mu.Lock()
	tab := tabs.open[place.ID]
	// A page at an address its server left goes only once it holds nothing (window_tab_follows.go).
	behind := tab != nil && !place.Own && tab.origin != origin && isEarlier(place.Profile, tab.origin)
	if tab != nil && !behind {
		tab.place, tab.origin = place, origin
	}
	tabs.mu.Unlock()
	if tab == nil {
		return errNoTabs
	}
	if behind {
		return nil
	}
	onMain(func() { tabViewGo(window, place.ID, address) })
	return nil
}

// make makes a tab's web view, hidden, on its place.
func (t *windowTabs) make(ctx context.Context, window *application.WebviewWindow, place TabPlace) (err error) {
	tab := &openTab{place: place, says: TabSays{ID: place.ID, Address: &place.Address}, made: make(chan struct{})}
	defer close(tab.made)
	t.mu.Lock()
	t.open[place.ID] = tab
	t.mu.Unlock()
	defer func() {
		if err != nil {
			t.forget(place.ID)
		}
	}()
	if place.Profile == localProfile {
		// The app's own server answers where it does this time.
		if parsed, err := url.Parse(place.Address); err == nil {
			if origin := ownServerOrigin(ctx); origin != "" {
				place.Address = origin + strings.TrimPrefix(place.Address, originOf(parsed))
			}
		}
	}
	place.Address = addressNow(place.Profile, place.Address)
	address, origin, err := tabAddress(place)
	if err != nil {
		return err
	}
	menuBarSignIns.readAgain(place.Profile)
	store, err := tabStores.storeFor(ctx, window, place, origin)
	if errors.Is(err, errServerAway) {
		t.mu.Lock()
		tab.place, tab.origin = place, origin
		t.mu.Unlock()
		tabFailed(place.ID)
		return nil
	}
	if err != nil {
		return err
	}
	if !place.Own {
		tabStores.carries(window, place.Profile, place.User, carryFirstWait, false)
		address = signedInTabAddress(ctx, place, origin, address)
	}
	t.mu.Lock()
	tab.place, tab.origin = place, origin
	t.mu.Unlock()
	opening := tabOpening{id: place.ID, address: address, own: place.Own, first: place.First, store: store}
	return application.InvokeSyncWithResult(func() error { return makeTabView(window, opening) })
}

// show shows a tab's web view, the one before it hidden: text being composed
// there is its page's before it goes out of sight.
func (t *windowTabs) show(window *application.WebviewWindow, id string) {
	t.mu.Lock()
	t.shown = id
	t.mu.Unlock()
	application.InvokeSync(func() {
		endTabComposing(window, "")
		showTabView(window, id)
		desktopBackground.serviceShown(id != "")
	})
}

// tabAddress is the address a tab's web view loads for its place, and the
// server the place is on.
func tabAddress(place TabPlace) (address, origin string, err error) {
	parsed, failed := url.Parse(place.Address)
	if failed != nil || place.ID == "" || len(place.Address) > maxLinkLength || parsed.User != nil {
		return "", "", errors.New("a tab shows a place on a server")
	}
	origin, ok := browserOrigin(originOf(parsed))
	if !ok {
		return "", "", errors.New("a tab shows a place on a server")
	}
	if !place.Own {
		return place.Address, origin, nil
	}
	if app.ServicePlace(parsed.Path) {
		return "", "", errors.New("a service's place is its server's page")
	}
	return ownPageOrigin + strings.TrimPrefix(place.Address, originOf(parsed)), origin, nil
}

// Keep keeps the row's tabs for the app's next start, as the row wrote them.
func (*Tabs) Keep(ctx context.Context, kept string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	if len(kept) > maxKeptTabs || !json.Valid([]byte(kept)) {
		return errors.New("the tabs kept can't be read")
	}
	return writeKeptTabs(kept)
}

// OpenInBrowser opens an address outside the window in this computer's browser.
func (*Tabs) OpenInBrowser(ctx context.Context, address string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	if kind, _ := newWindowKindOf(address); kind != newWindowOutside {
		return errors.New("only an address outside the app opens in the browser")
	}
	return openInBrowser(address)
}

// Ask has the row open an address asked for by one of the app's own pages: a
// page in a tab, the start screen.
func (*Tabs) Ask(ctx context.Context, asked TabOpen) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	tabs.ask(asked)
	return nil
}

// ask hands the row an address to open, once it has started.
func (t *windowTabs) ask(asked TabOpen) {
	t.mu.Lock()
	if asked.From == "tab" && asked.Beside == "" {
		asked.Beside = t.shown
	}
	if !t.started {
		t.waiting = append(t.waiting, asked)
		if len(t.waiting) > maxWaitingLink {
			t.waiting = t.waiting[1:]
		}
		t.mu.Unlock()
		return
	}
	t.mu.Unlock()
	tellRow(tabOpenEvent, asked)
}

// Menu shows a tab's menu as the system's own at a place in the row, and
// gives what the line chosen does, "" for none.
func (*Tabs) Menu(ctx context.Context, parts [][]TabMenuLine, x, y float64) (string, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return "", err
	}
	return showTabMenu(window, parts, x, y), nil
}

// AskClose asks before a tab closes, over the window, and says whether it does.
func (*Tabs) AskClose(ctx context.Context, ask TabAsk) (bool, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return false, err
	}
	return askOverWindow(window, ask), nil
}

// Grip is where the row's tabs are now, which the row says as they move or
// size: a press there in a window behind others goes to the tab at once.
func (*Tabs) Grip(ctx context.Context, grip TabGrip) error {
	window, err := tabsWindow(ctx)
	if err != nil {
		return err
	}
	onMain(func() { setTabGrip(window, grip) })
	return nil
}

// tellRow tells the row's page something, and no other: an event of its
// window's, what it says in its detail.
func tellRow(event string, data any) {
	window := links.appWindow()
	said, err := json.Marshal(data)
	if window == nil || err != nil {
		return
	}
	name, err := json.Marshal(event)
	if err != nil {
		return
	}
	script := "window.dispatchEvent(new CustomEvent(" + string(name) + ",{detail:" + string(said) + "}))"
	onMain(func() { tabViewRun(window, tabRow, script) })
}

// tabMemoryEvery is how often the row hears what the tabs' pages use.
const tabMemoryEvery = time.Minute

var tabMemoryFollowed sync.Once

// followTabMemory tells the row what the tabs' pages use now and again, and
// at once as the computer runs short.
func followTabMemory(window *application.WebviewWindow) {
	tabMemoryFollowed.Do(func() {
		short := make(chan bool, 1)
		watchMemoryShort(func(now bool) {
			select {
			case short <- now:
			default:
			}
		})
		go func() {
			runsShort := false
			for {
				select {
				case runsShort = <-short:
				case <-time.After(tabMemoryEvery):
				}
				tellRow(tabMemoryEvent, TabMemory{Pages: tabMemory(window), Short: runsShort})
			}
		}()
	})
}
