//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
)

// What a store keeps at its server's earlier address comes along to the new
// one. A browser's pages, and a tab's, keep things by address; the tabs open at
// the new one by themselves.
//
// First comes what the account wrote there that no server has yet — words in a
// messenger's box as the app was closed away from its server, a file changed
// offline: it is read at the one address and put at the other
// (shared-web/src/writtenCarried.ts), where the pages have it in its place
// again, and only then taken out at the first. The pages it is done in are the
// app's own, empty ones, made as if they had come from those addresses: nobody
// there is asked for anything, so what was written comes along though the
// earlier address answers nothing any more, or someone else now, and it goes to
// no one but the address the window's own page says the server is at. What
// can't come, as something else stands in its place, is tried again as the app
// starts, and the new address's pages say so meanwhile.
//
// Then, while the earlier address still forwards, the sign-ins there and how
// the app is shown go the way a browser's do, by the page that address answers
// with (internal/app/address_handoff_pages.go), opened once, never shown.

const (
	// carryTries is at how many starts of the app a tab opened first tries it
	// at an address that didn't answer; whoever signs out or goes with the
	// server later tries it again.
	carryTries = 3

	// carryWait is how long a tab that follows its server waits for its store
	// to have come along, and carryFirstWait a tab opened first.
	carryWait      = 6 * time.Second
	carryFirstWait = 1500 * time.Millisecond
	// carryGoes is how long the earlier address's page is given to go on.
	carryGoes = 20 * time.Second
	// carriedPlace is a place of the server's with nothing of its own to
	// load, a file there isn't, which the empty pages are at too.
	carriedPlace = "/robots.txt"
	// maxCarried is the longest answer of an unseen page's: what an account
	// wrote comes in as many as it takes.
	maxCarried = 16 << 20
)

// carrying are the stores on their way now, each closed as it is done, and
// those tried since the app started.
var carrying = struct {
	mu    sync.Mutex
	going map[string]chan struct{}
	tried map[string]bool
}{going: map[string]chan struct{}{}, tried: map[string]bool{}}

// leftAt keeps, for each store of a server's accounts, the address the server
// left for the one it is at now, till it came along.
func (book *tabStoreBook) leftAt(profile, was, now string) {
	for _, one := range book.at(profile) {
		book.change(profile, one.User, func(one *tabStore) {
			if one.Earlier == "" || one.Earlier == now {
				one.Earlier, one.EarlierTries = was, 0
			}
		})
	}
	carrying.mu.Lock()
	defer carrying.mu.Unlock()
	clear(carrying.tried)
}

// carries has what an account's store keeps at the address its server left
// come along, once no page of the store's is open there, and waits for it at
// most so long; anew, though it was tried before.
func (book *tabStoreBook) carries(window *application.WebviewWindow, profile, user string, most time.Duration, anew bool) {
	one, there := book.of(profile, user)
	now := menuBarOrigin(profile)
	if !there || one.Earlier == "" || now == "" || !anew && one.EarlierTries >= carryTries || tabs.awakeAt(profile, user, one.Earlier) {
		return
	}
	key := profile + "\n" + user
	carrying.mu.Lock()
	done, going := carrying.going[key]
	if !going && (anew || !carrying.tried[key]) {
		done, going = make(chan struct{}), true
		carrying.going[key], carrying.tried[key] = done, true
		go func() {
			defer func() {
				carrying.mu.Lock()
				delete(carrying.going, key)
				carrying.mu.Unlock()
				close(done)
			}()
			book.carry(window, one, now)
		}()
	}
	carrying.mu.Unlock()
	if !going {
		return
	}
	select {
	case <-done:
	case <-time.After(most):
	}
}

// carry does so.
func (book *tabStoreBook) carry(window *application.WebviewWindow, one tabStore, now string) {
	left, wrote := tabs.writingComesAlong(window, one, now)
	to, _ := goesOnTo(context.Background(), one.Earlier, menuBarSignIns.identity(one.Earlier))
	// An address that forwards nowhere, or elsewhere, has nothing more to bring.
	came := to != now || tabs.signInsComeAlong(window, one, now)
	book.change(one.Profile, one.User, func(kept *tabStore) {
		if !came {
			kept.EarlierTries++
		}
		if kept.Earlier != one.Earlier {
			return
		}
		if wrote {
			kept.EarlierLeft = left > 0
		}
		if (came || kept.EarlierTries >= carryTries) && wrote && left == 0 {
			kept.Earlier, kept.EarlierTries = "", 0
		}
	})
}

// writtenAsked is what is asked of an account's writing in a store at an
// address (shared-web/src/writtenCarried.ts): to give some of it (none of the
// rest), or more of what it gives; to keep what is given, once all its pieces
// are there (On for one before the last); to let go of the entries named, and
// give what is next; or to note how much stays at the address it is From.
type writtenAsked struct {
	Origin string   `json:"origin"`
	Ask    int      `json:"ask"`
	User   string   `json:"user"`
	More   bool     `json:"more,omitempty"`
	Keeps  string   `json:"keeps,omitempty"`
	On     bool     `json:"on,omitempty"`
	Drops  []string `json:"drops,omitempty"`
	Left   *int     `json:"left,omitempty"`
	From   string   `json:"from,omitempty"`
}

// writtenSaid is the answer: a piece of what is written there, "" for nothing
// more to give, with how much stays; or the names of the entries kept.
type writtenSaid struct {
	Ask   int      `json:"ask"`
	May   bool     `json:"may"`
	Kept  string   `json:"kept"`
	More  bool     `json:"more"`
	Left  int      `json:"left"`
	Names []string `json:"names"`
}

// writingComesAlong takes what an account wrote in a store from its server's
// earlier address to the one it is at now, and says how much stays there; not
// done where a page of either didn't answer.
func (t *windowTabs) writingComesAlong(window *application.WebviewWindow, one tabStore, now string) (left int, done bool) {
	here, ok := t.unseenPage(window, one, tabOpening{address: one.Earlier + carriedPlace, empty: true}, &writtenAsked{User: one.User})
	if !ok {
		return 0, false
	}
	defer here.goes()
	var there *unseenPage
	defer func() {
		if there != nil {
			there.goes()
		}
	}()
	// The page at the new address is there once something is asked of it.
	keeps := func(asked writtenAsked) (writtenSaid, bool) {
		asked.User = one.User
		if there != nil {
			return there.asks(asked)
		}
		page, ok := t.unseenPage(window, one, tabOpening{address: now + carriedPlace, empty: true}, &asked)
		if !ok {
			return writtenSaid{}, false
		}
		there = page
		return there.answer()
	}
	written, ok := here.answer()
	for ok && written.Kept != "" {
		// Handed on as it comes: what is on its way is never whole here.
		kept := writtenSaid{}
		for {
			if kept, ok = keeps(writtenAsked{Keeps: written.Kept, On: written.More}); !ok {
				return 0, false
			}
			if !written.More {
				break
			}
			if written, ok = here.asks(writtenAsked{User: one.User, More: true}); !ok {
				return 0, false
			}
		}
		written, ok = here.asks(writtenAsked{User: one.User, Drops: kept.Names})
	}
	if ok && (written.Left > 0 || one.EarlierLeft) {
		_, ok = keeps(writtenAsked{Left: &written.Left, From: one.Earlier})
	}
	return written.Left, ok
}

// signInsComeAlong has a store's sign-ins at its server's earlier address, and
// how the app is shown there, go to the one it is at now by the page the
// earlier address answers with, and says whether they did.
func (t *windowTabs) signInsComeAlong(window *application.WebviewWindow, one tabStore, now string) bool {
	here, ok := t.unseenPage(window, one, tabOpening{address: one.Earlier + carriedPlace}, nil)
	if !ok {
		return false
	}
	defer here.goes()
	// The page goes on to where it was held from going till now, by itself, as the new address asks whence it comes.
	late := time.After(carryGoes)
	leads := ""
	select {
	case leads = <-here.tab.leads:
	case <-late:
		return false
	}
	to, err := json.Marshal(leads)
	if err != nil {
		return false
	}
	arrived := make(chan struct{})
	t.mu.Lock()
	here.tab.arrives, here.tab.arrived = now, arrived
	t.mu.Unlock()
	onMain(func() { tabViewRun(window, here.id, "location.replace("+string(to)+")") })
	select {
	case <-arrived:
		return true
	case <-late:
		return false
	}
}

// goesOn says whether an unseen page may go to an address by itself: to the
// one its server is at now, once it is let; where it leads is noted till
// then. Under mu.
func (tab *openTab) goesOn(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil {
		return false
	}
	if tab.arrives == "" && tab.leads != nil {
		select {
		case tab.leads <- address:
		default:
		}
	}
	return tab.arrives != "" && originOf(parsed) == tab.arrives
}

// arrivesNow notes that an unseen page is through the page that takes the
// sign-ins in, on its way to the place it was opened for; under mu.
func (tab *openTab) arrivesNow() {
	if parsed, err := url.Parse(tab.at); err == nil && tab.arrives != "" && originOf(parsed) == tab.arrives && !app.AddressHandoffArrival(parsed.Path) {
		close(tab.arrived)
		tab.arrives = ""
	}
}

// unseenPage is a page of a server's in a store, never shown, that a script of
// the app's is asked in.
type unseenPage struct {
	window *application.WebviewWindow
	id     string
	tab    *openTab
	said   chan string
	origin string
	ask    int
}

// unseenPage opens one, asked that as it opens (nothing for nil).
func (t *windowTabs) unseenPage(window *application.WebviewWindow, one tabStore, opening tabOpening, asked *writtenAsked) (*unseenPage, bool) {
	parsed, err := url.Parse(opening.address)
	if err != nil {
		return nil, false
	}
	page := &unseenPage{window: window, said: make(chan string, 1), origin: originOf(parsed)}
	t.mu.Lock()
	signInsNumber++
	page.id, page.ask = "carries-"+strconv.Itoa(signInsNumber), signInsNumber
	page.tab = &openTab{place: TabPlace{ID: page.id, Address: opening.address, Profile: one.Profile}, origin: page.origin, says: TabSays{ID: page.id},
		made: make(chan struct{}), unseen: true, rest: page.said, leads: make(chan string, 1)}
	close(page.tab.made)
	t.open[page.id] = page.tab
	t.mu.Unlock()
	opening.id, opening.store = page.id, one.Store
	if asked != nil {
		opening.first = page.script(*asked)
	}
	if asked != nil && opening.first == "" || application.InvokeSyncWithResult(func() error { return makeTabView(window, opening) }) != nil {
		page.goes()
		return nil, false
	}
	return page, true
}

// script asks that of the page.
func (page *unseenPage) script(asked writtenAsked) string {
	asked.Origin, asked.Ask = page.origin, page.ask
	tabs.mu.Lock()
	script := tabs.written
	tabs.mu.Unlock()
	given, err := json.Marshal(asked)
	if err != nil || script == "" {
		return ""
	}
	return "(" + script + ")(" + string(given) + ")"
}

// asks asks something more of it.
func (page *unseenPage) asks(asked writtenAsked) (writtenSaid, bool) {
	page.ask++
	script := page.script(asked)
	onMain(func() { tabViewRun(page.window, page.id, script) })
	return page.answer()
}

// answer waits for what it was asked last.
func (page *unseenPage) answer() (writtenSaid, bool) {
	late := time.After(signInsWait)
	for {
		select {
		case text := <-page.said:
			said := writtenSaid{}
			if json.Unmarshal([]byte(text), &said) != nil || said.Ask != page.ask {
				continue
			}
			return said, said.May
		case <-late:
			return writtenSaid{}, false
		}
	}
}

// goes lets go of the page.
func (page *unseenPage) goes() {
	application.InvokeSync(func() { removeTabView(page.window, page.id) })
	tabs.forget(page.id)
}
