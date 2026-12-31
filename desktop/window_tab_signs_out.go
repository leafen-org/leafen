//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Signing out, in a window of tabs. A service's page signs out by going to
// the server's sign-out (shared-web/src/commonSignIn.ts openSignOut); in a
// tab that would end the tab's own sign-in there alone, the app still signed
// in. So the window's own page signs the account out, as "Log out" on the
// start screen does, asking what that asks.
//
// However an account leaves the app, its tabs go with it (the row's
// dropTabs), and then the sign-in they had at the server's address is ended
// too (EndSignIn): made by a code of the app's, it is another one on the
// server than the app's, which would go on. Till it is, its store stays that
// account's, and no other account's tab opens in it.

// signOutPath is the sign-out's address on a server (commonSignIn.ts
// SIGN_OUT_PATH), and signOutPressedKey where a page keeps the word of a
// press of "Log out" in it (PRESSED_KEY).
const (
	signOutPath       = "/logout"
	signOutPressedKey = "leafen:v2:sign-out-pressed"
)

// signOutFromTab has the window's own page sign out the account of a tab
// whose page goes to its server's sign-out: at once for a press of "Log out"
// in it, and asking first for anything else that led there, as the server's
// own page does.
func signOutFromTab(place TabPlace, address string) {
	window := links.appWindow()
	parsed, err := url.Parse(address)
	if window == nil || err != nil {
		return
	}
	pressed := tabs.signOutPressed(window, place.ID, parsed)
	// Kept, the account goes back to the tab, at the place it shows.
	asked := parsed.Query()
	asked.Set("stays", tabs.pathShown(place.ID))
	asked.Set("tab", place.ID)
	tabs.ask(TabOpen{Address: "/", From: "app"})
	links.openPlace(WindowPlace{Profile: place.Profile, User: place.User, Path: signOutPath + "?" + asked.Encode(), Pressed: pressed})
}

// SignOut has the window's own page sign out accounts other than the asking
// tab's alone (web/src/lib/signOutTurns.ts): one on a profile, everyone there
// with no user named, everyone in the app with no profile either. Done in the
// tab, "Log out of all accounts" ended with the first account, which took its
// tabs with it, that one too, and the others stayed signed in with nothing
// said.
func (*Tabs) SignOut(ctx context.Context, profile, user string) error {
	if _, err := tabsWindow(ctx); err != nil {
		return err
	}
	tabs.mu.Lock()
	tab := tabs.shown
	tabs.mu.Unlock()
	place := WindowPlace{Profile: profile, User: user, Path: tabs.pathShown(tab), SignsOut: true, Tab: tab}
	tabs.ask(TabOpen{Address: "/", From: "app"})
	links.openPlace(place)
	return nil
}

// pathShown is the path on its server of the place a tab shows, "/" for a tab
// that is gone.
func (t *windowTabs) pathShown(id string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[id]
	if tab == nil {
		return "/"
	}
	address := tab.place.Address
	if tab.says.Address != nil {
		address = *tab.says.Address
	}
	return strings.TrimPrefix(address, tab.origin)
}

// signOutPressed says whether a press of "Log out" in a tab's page led to the
// sign-out's address: the word in it is the one the page keeps, which only a
// page of this server can have put there. It is taken, so it counts once.
func (t *windowTabs) signOutPressed(window *application.WebviewWindow, id string, address *url.URL) bool {
	carried, err := url.ParseQuery(address.Fragment)
	if err != nil || carried.Get("pressed") == "" {
		return false
	}
	word, err := json.Marshal(carried.Get("pressed"))
	if err != nil {
		return false
	}
	_, pressed := t.askTab(window, id, func(ask string) string {
		return `(()=>{let kept="";try{kept=sessionStorage.getItem("` + signOutPressedKey + `")??"";sessionStorage.removeItem("` + signOutPressedKey +
			`")}catch{}document.documentElement.setAttribute("data-leafen-tab-rest",JSON.stringify({ask:` + ask + `,may:kept===` + string(word) + `}))})()`
	})
	return pressed
}

// TabSignInLeft is an account that left the app, and where its server answered.
type TabSignInLeft struct {
	Profile string `json:"profile"`
	User    string `json:"user"`
	Origin  string `json:"origin"`
}

// EndSignIn ends the sign-in the window's tabs had at a server's address for
// an account that left the app, once its tabs' pages have gone. What else the
// store it was in keeps stays there, the account's (window_tab_stores.go). It
// says whether that is done: where it isn't — the server doesn't answer —, the
// row asks again later.
func (*Tabs) EndSignIn(ctx context.Context, left TabSignInLeft) (bool, error) {
	window, err := tabsWindow(ctx)
	if err != nil {
		return false, err
	}
	if origin, ok := browserOrigin(left.Origin); !ok || origin != left.Origin || left.User == "" {
		return false, errors.New("only an account's login at a server's address ends")
	}
	if now := menuBarOrigin(left.Profile); left.Profile == localProfile && now != left.Origin {
		// The app's own server answers elsewhere since: what was kept at that address opens nothing, and another program may answer there now.
		if now != "" {
			tabStores.ended(window, left)
		}
		return now != "", nil
	}
	tabs.accountGoes(window, left)
	if isEarlier(left.Profile, left.Origin) {
		// The server moved since: the sign-in comes along to where it is now, and ends there.
		tabStores.carries(window, left.Profile, left.User, carryGoes, true)
		left.Origin = menuBarOrigin(left.Profile)
	}
	if !serverAnswersAt(ctx, left.Origin) {
		return false, nil
	}
	one, _ := tabStores.of(left.Profile, left.User)
	if _, done := tabs.signInsAt(window, left.Profile, left.Origin, one.Store, signInsAsked{Ends: []string{left.User}}); !done {
		return false, nil
	}
	tabStores.ended(window, left)
	return true, nil
}

// accountGoes has the pages of an account's tabs on a server go, and waits:
// each writes down what it hasn't sent while its sign-in still counts.
func (t *windowTabs) accountGoes(window *application.WebviewWindow, left TabSignInLeft) {
	t.mu.Lock()
	ids := []string{}
	for id, tab := range t.open {
		if !tab.place.Own && !tab.unseen && tab.origin == left.Origin && tab.place.User == left.User {
			ids = append(ids, id)
		}
	}
	t.mu.Unlock()
	var going sync.WaitGroup
	for _, id := range ids {
		going.Go(func() { t.goes(window, id, tabClosesPageScript, pageLeaveWait) })
	}
	going.Wait()
}

// serverAnswersAt says whether the server the app knows answers at an
// address, its identity the one remembered there.
func serverAnswersAt(ctx context.Context, origin string) bool {
	ctx, cancel := context.WithTimeout(ctx, tabSignInWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+signInsPage, nil)
	if err != nil {
		return false
	}
	response, err := askServer(origin, menuBarSignIns.identity(origin), request)
	if err != nil {
		return false
	}
	_ = response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// signInsPage is the page of a server's the script on its sign-ins runs in:
// an answer of a few words, with nothing of its own that runs. It is opened
// as it is: behind a login code, or at the address of a file there isn't, the
// server's whole screens would open instead.
const signInsPage = "/api/leafen/v1/health"

// signInsWait is the most that script is waited for.
const signInsWait = 20 * time.Second

// signInsAsked is what is asked of the sign-ins a store holds at a server's
// address: to end those of some accounts (Ends), or of all but some (Keeps);
// how much of an account's the server doesn't have yet (Counts); to let go of
// all an account keeps there (Forgets).
type signInsAsked struct {
	Origin  string   `json:"origin"`
	Ask     int      `json:"ask"`
	Ends    []string `json:"ends"`
	Keeps   []string `json:"keeps"`
	Counts  string   `json:"counts"`
	Forgets string   `json:"forgets"`
}

// signInsSaid is the answer: the accounts still signed in there, by their ids
// alone, and what was counted.
type signInsSaid struct {
	Ask    int      `json:"ask"`
	May    bool     `json:"may"`
	Held   []string `json:"held"`
	Unsent int      `json:"unsent"`
}

// signInsNumber names the pages that are asked; under tabs.mu.
var signInsNumber int

// signInsAt asks that in a page of the address's in the store, never shown
// (shared-web/src/signInsHeld.ts), and says whether it is done.
func (t *windowTabs) signInsAt(window *application.WebviewWindow, profile, origin, store string, asked signInsAsked) (signInsSaid, bool) {
	answer := make(chan string, 1)
	t.mu.Lock()
	signInsNumber++
	asked.Origin, asked.Ask = origin, signInsNumber
	id := "sign-ins-" + strconv.Itoa(signInsNumber)
	tab := &openTab{place: TabPlace{ID: id, Address: origin + signInsPage, Profile: profile}, origin: origin, says: TabSays{ID: id},
		made: make(chan struct{}), unseen: true, rest: answer}
	close(tab.made)
	t.open[id] = tab
	script := t.signIns
	t.mu.Unlock()
	defer func() {
		application.InvokeSync(func() { removeTabView(window, id) })
		t.forget(id)
	}()
	given, err := json.Marshal(asked)
	if err != nil || script == "" {
		return signInsSaid{}, false
	}
	if err := application.InvokeSyncWithResult(func() error {
		return makeTabView(window, tabOpening{id: id, address: tab.place.Address, first: "(" + script + ")(" + string(given) + ")", store: store})
	}); err != nil {
		return signInsSaid{}, false
	}
	select {
	case text := <-answer:
		said := signInsSaid{}
		if json.Unmarshal([]byte(text), &said) != nil || said.Ask != asked.Ask {
			return signInsSaid{}, false
		}
		return said, said.May
	case <-time.After(signInsWait):
		return signInsSaid{}, false
	}
}
