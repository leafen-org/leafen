//go:build (darwin && !ios) || windows || (linux && !android)

package main

import "encoding/json"

// What the row of tabs and the window say to each other (window_tabs.go), as
// the row's page reads and writes it (web/src/lib/windowTabs/windowSide.ts).

// What the row hears from the window: each carries what its type below says.
const (
	// A tab's page went somewhere, or says something else of itself (TabSays).
	tabSaysEvent = "leafen:tab-says"
	// An address to open (TabOpen).
	tabOpenEvent = "leafen:tab-open"
	// A key of the tabs' pressed: what it does ("new", "close", "reopen", "next", "previous", "1" to "9").
	tabKeyEvent = "leafen:tab-key"
	// What each tab's page uses of the computer's memory (TabMemory).
	tabMemoryEvent = "leafen:tabs-memory"
	// A tab chosen in the window of every tab: its id.
	tabPickedEvent = "leafen:tabs-picked"
	// The row's place by the window's buttons changed, as in full screen (TabsRoom).
	tabsRoomEvent = "leafen:tabs-room"
	// The ground the window's own page has along its top, which home goes on into ("r,g,b", "" for none).
	homeGroundEvent = "leafen:home-ground"
)

// tabRow is the row's web view's id among the tabs' (tabViewRun), and
// tabRowPage its page in the app.
const (
	tabRow     = "row"
	tabRowPage = "/window-tabs.html"
)

// tabRowHeight is how tall the row is, as its page draws it
// (web/src/components/windowTabs/TabStrip.module.css).
const tabRowHeight = 41

// tabHeight is how tall a tab is, at the row's foot (the same file).
const tabHeight = 34

// tabRowOpening is what a system makes the row's web view with.
func tabRowOpening() tabOpening {
	return tabOpening{id: tabRow, address: ownPageOrigin + tabRowPage, own: true}
}

// TabsRoom is the end of the row the window's own buttons are at, "start" or
// "end", and how much of the row's page they cover.
type TabsRoom struct {
	Buttons string `json:"buttons"`
	Room    int    `json:"room"`
}

// TabsStart is what the row starts from.
type TabsStart struct {
	// Kept is the tabs as the row last kept them, "" for none.
	Kept string `json:"kept"`
	// Live are the tabs whose web views are there already: the row's page
	// loaded again while they went on.
	Live []TabSays `json:"live"`
	TabsRoom
	// Keys are the words of the keys the tabs' menu names.
	Keys TabKeyWords `json:"keys"`
	// Memory is the computer's, in bytes.
	Memory uint64 `json:"memory"`
	// Home is the ground the window's own page said last, which home goes on
	// into: the page may say it before the row is there to hear it.
	Home string `json:"home"`
}

// TabPlace is a tab and the place it shows: an address on a server, that
// server's profile in the app and the account there. Own says the place is a
// page of the server the window's own page is on, which the app's own page
// shows; First is a script its first page runs before any of its own, which
// gives back what the tab kept as it rested.
type TabPlace struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	Profile string `json:"profile"`
	User    string `json:"user"`
	Own     bool   `json:"own"`
	First   string `json:"first"`
}

// TabSays is what changed of a tab's page: what isn't named stays as it was.
type TabSays struct {
	ID      string  `json:"id"`
	Address *string `json:"address,omitempty"`
	Name    *string `json:"name,omitempty"`
	Icon    *string `json:"icon,omitempty"`
	// State is the page's mark as it wrote it (shared-web/src/tabState.ts).
	State *string `json:"state,omitempty"`
	// Ground is the color the page has along its top, its red, green and blue,
	// which the tab goes on into it (web/src/lib/windowTabs/grounds.ts).
	Ground *string `json:"ground,omitempty"`
	// User is the account one of the app's own pages shows now, and Profile its server where the person went to another in
	// it; no other page says whose its tab is.
	User    *string `json:"user,omitempty"`
	Profile *string `json:"profile,omitempty"`
	// Gone: the page's process ended by itself; it opens again as it is shown.
	Gone bool `json:"gone,omitempty"`
	// Saved: what it was opened for is a file, which downloads; it closes.
	Saved bool `json:"saved,omitempty"`
}

// ownPageShows is whose a tab is now, where its page is one of the app's own
// that says so in its state: the account, and the server, the person went to in
// it are the tab's from then on, its place on that server.
func (t *windowTabs) ownPageShows(id, state string) (whose TabSays) {
	shows := struct{ User, Server, Workspace string }{}
	if json.Unmarshal([]byte(state), &shows) != nil || shows.User == "" {
		return whose
	}
	origin := menuBarOrigin(shows.Server)
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[id]
	if tab == nil || !tab.place.Own {
		return whose
	}
	if said := shows.User + " " + shows.Server + " " + shows.Workspace; tab.whose != said {
		tab.whose = said
		quickSearch.personMayHaveGone()
	}
	tab.place.User, whose.User = shows.User, &shows.User
	if origin != "" && shows.Server != tab.place.Profile {
		tab.place.Profile, tab.origin = shows.Server, origin
		whose.Profile = &shows.Server
		if address := tabPlaceShown(tab, tab.at); address != "" {
			whose.Address = &address
		}
	}
	return whose
}

// unreadSaid hears how much a tab's page says is unread: as that changes — something came, or was read there —, the menu
// bar asks for the count its icon shows without waiting for its turn.
func (t *windowTabs) unreadSaid(id, state string) {
	says := struct {
		Unread int `json:"unread"`
	}{}
	if json.Unmarshal([]byte(state), &says) != nil {
		return
	}
	t.mu.Lock()
	tab := t.open[id]
	changed := tab != nil && tab.unread != says.Unread
	if changed {
		tab.unread = says.Unread
	}
	t.mu.Unlock()
	if changed {
		menuBarSignIns.askSoon()
	}
}

// nowOf takes from `whose` what it names of the tab's account, server and place (ownPageShows).
func (says *TabSays) nowOf(whose TabSays) {
	if whose.User != nil {
		says.User = whose.User
	}
	if whose.Profile != nil {
		says.Profile = whose.Profile
	}
	if whose.Address != nil {
		says.Address = whose.Address
	}
}

// TabOpen is an address to open, and who asks: "app" — a notice, the command
// search, a link handed to the app —, or "tab", a link in the page of the tab
// Beside. Again asks for a place open already once more. Tab is the very tab
// to go back to while it is there, the same place being open in two.
type TabOpen struct {
	Tab     string `json:"tab"`
	Address string `json:"address"`
	From    string `json:"from"`
	Beside  string `json:"beside"`
	Again   bool   `json:"again"`
	Profile string `json:"profile"`
	User    string `json:"user"`
}

// TabMemory is each tab's page's memory, in bytes, by its id, and whether the
// computer runs short of it.
type TabMemory struct {
	Pages map[string]uint64 `json:"pages"`
	Short bool              `json:"short"`
}

// TabRested is a tab's answer as it was asked to rest: whether its page was
// let go, and its answer as it wrote it (shared-web/src/tabRest.ts).
type TabRested struct {
	Rested bool   `json:"rested"`
	Answer string `json:"answer"`
}

// TabMenuLine is a line of a tab's menu: what it does, its words, its keys
// and whether it can't be pressed now.
type TabMenuLine struct {
	Does  string `json:"does"`
	Words string `json:"words"`
	Keys  string `json:"keys"`
	Off   bool   `json:"off"`
}

// TabAsk is the question before a tab closes.
type TabAsk struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Yes    string `json:"yes"`
	No     string `json:"no"`
}

// TabsAll is the window of every tab, under a button of the row's: the
// button's end and foot in the row, and the tabs as that window's page reads
// them.
type TabsAll struct {
	Open bool    `json:"open"`
	End  float64 `json:"end"`
	Foot float64 `json:"foot"`
	Tabs string  `json:"tabs"`
}

// TabGrip is where the row's tabs are, in its page's pixels from its top
// left: on a Mac a window behind others takes a first press there at once
// (window_tabs_darwin_grip.m). None where Right isn't past X.
type TabGrip struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}
