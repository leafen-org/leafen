//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"sync"
	"time"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/signinreturn"
)

// A login gone through again, from a tab. Before what can't be undone a
// server has the person of an account with no password or passkey of its own
// go through the login they come in by again (internal/app/reauth_sso.go). A
// service's screen in a browser opens it in a window beside itself; in a tab
// no such window comes back to it, and some logins refuse a web view. So the
// page says which login it began, and the app does for it what it does for
// its own pages (signin.go): opens it in the computer's browser, waits at a
// loopback address for what comes back, and gives it to that tab.
//
// What a page may have the app do so is one thing, and what it is given is
// of use to it alone:
//
//   - it opens a login its own server began to confirm a person, and nothing
//     else (app.LoginAgainFromApp), once for a press in the page;
//   - the server gives the code of such a login to the app that waits for it,
//     and takes it with the verifier made here for this one login, and with
//     the ticket the page alone has: from that sign-in, for that action, once,
//     within ten minutes;
//   - the answer goes to the tab that asked, while it is there on its server:
//     a page loaded there since asked for nothing, and hears nothing in it.
//
// So a login's address opened by anyone but the app — one person sending it
// to another — brings no tab anything: what comes back goes to the computer
// it was opened on, where no app waits for it.

// A login of an installed app's by the registration the app carries is another
// such (app_logins.go): the server begins it at an address of its own, too, but
// what comes back is of use to the server, so its person is asked first
// whether that server gets it. The press for it is made in the app's screen, a
// frame a tab's page alone knows of; a page could have the browser open an
// address with none already (tabWay), and it opens no more by this.

// tabLoginEvent brings a tab's page the answer (shared-web/src/companyLogin.ts).
const tabLoginEvent = "leafen:tab-login"

// tabLoginAsked is what a tab's page says of a login: what it names it by and
// the start its server gave it, or that it waits for it no more.
type tabLoginAsked struct {
	Ask   string `json:"ask"`
	Start string `json:"start"`
	Ends  bool   `json:"ends"`
	// Path, Host and Expects are of an app's login (signinreturn.AppLogin), and
	// Came what the page says came of it.
	Path    string        `json:"path"`
	Host    string        `json:"host"`
	Expects string        `json:"expects"`
	Came    *tabLoginCame `json:"came"`
}

type tabLoginCame struct {
	Account string `json:"account"`
	App     string `json:"app"`
	Held    bool   `json:"held"`
}

// tabLoginAnswer is what it is told: the code that came back with its
// verifier, or neither where nothing did.
type tabLoginAnswer struct {
	Ask      string `json:"ask"`
	Code     string `json:"code,omitempty"`
	Verifier string `json:"verifier,omitempty"`
	// Query is what an app's login came back with.
	Query string `json:"query,omitempty"`
}

// tabLoginsWay is the logins tabs wait for, one a tab.
type tabLoginsWay struct {
	mu      sync.Mutex
	returns *SignInReturn
	under   map[string]tabLoginUnder
	// apps are the apps' logins, one a tab.
	apps map[string]*tabAppLogin
}

type tabLoginUnder struct{ ask, id string }

// tabAppLogin is an app's login a tab waits for, or whose outcome its page is
// still to say.
type tabAppLogin struct {
	ask  string
	ends context.CancelFunc
	tell func(signinreturn.AppLoginCame)
}

var tabLogins = &tabLoginsWay{returns: newSignInReturn(), under: map[string]tabLoginUnder{}, apps: map[string]*tabAppLogin{}}

// asked takes what a tab's page said.
func (logins *tabLoginsWay) asked(tab, said string) {
	asked := tabLoginAsked{}
	if json.Unmarshal([]byte(said), &asked) != nil || asked.Ask == "" || len(asked.Ask) > 64 {
		return
	}
	if asked.Ends {
		logins.ends(tab, asked.Ask)
		return
	}
	if asked.Came != nil {
		logins.came(tab, asked.Ask, *asked.Came)
		return
	}
	if asked.Expects != "" {
		if origin, user, there := tabs.serverOf(tab); there {
			go logins.goesForApp(tab, origin, user, asked)
		} else {
			tabs.tellLogin(tab, origin, tabLoginAnswer{Ask: asked.Ask})
		}
		return
	}
	origin, may := tabs.beginsLogin(tab)
	if !may {
		// Told so, the page doesn't wait for what won't come.
		tabs.tellLogin(tab, origin, tabLoginAnswer{Ask: asked.Ask})
		return
	}
	go logins.goes(tab, origin, asked)
}

// beginsLogin says whether a tab's page may begin a login now, and the server
// it is on: a server's own page, not one a sign-in took it to, for a press in
// it a moment ago, which it takes.
func (t *windowTabs) beginsLogin(id string) (origin string, may bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[id]
	if tab == nil {
		return "", false
	}
	if tab.place.Own || tab.unseen || tab.away || tab.failed || tab.leaving != nil ||
		tab.pressedAt.IsZero() || time.Since(tab.pressedAt) > tabLateOpens {
		return tab.origin, false
	}
	if at, err := url.Parse(tab.at); err != nil || originOf(at) != tab.origin {
		return tab.origin, false
	}
	tab.pressedAt = time.Time{}
	return tab.origin, true
}

// serverOf is the server a tab's page is on and whose account it shows there,
// for one of a server's own pages, at that server now.
func (t *windowTabs) serverOf(id string) (origin, user string, there bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tab := t.open[id]
	if tab == nil {
		return "", "", false
	}
	at, err := url.Parse(tab.at)
	return tab.origin, tab.place.User, !tab.place.Own && !tab.unseen && !tab.away && !tab.failed && tab.leaving == nil && err == nil && originOf(at) == tab.origin
}

// goesForApp goes through an app's login and brings the tab what comes back,
// once its person let that server have it.
func (logins *tabLoginsWay) goesForApp(tab, origin, user string, asked tabLoginAsked) {
	ctx, ends := context.WithCancel(context.Background())
	mine := &tabAppLogin{ask: asked.Ask, ends: ends}
	logins.mu.Lock()
	if before := logins.apps[tab]; before != nil {
		before.ends()
	}
	logins.apps[tab] = mine
	logins.mu.Unlock()
	query, tell := goThroughAppLogin(ctx, origin, user, signinreturn.AppLogin{Start: asked.Start, Path: asked.Path, Host: asked.Host, Expects: asked.Expects})
	logins.mu.Lock()
	mine.tell = tell
	ended := ctx.Err() != nil
	logins.mu.Unlock()
	if !ended {
		tabs.tellLogin(tab, origin, tabLoginAnswer{Ask: asked.Ask, Query: query})
	}
}

// came takes what a tab's page says came of its app's login.
func (logins *tabLoginsWay) came(tab, ask string, said tabLoginCame) {
	logins.mu.Lock()
	mine := logins.apps[tab]
	if mine == nil || mine.ask != ask || mine.tell == nil {
		logins.mu.Unlock()
		return
	}
	delete(logins.apps, tab)
	logins.mu.Unlock()
	mine.tell(signinreturn.AppLoginCame{Connected: said.App != "", Held: said.Held, Account: said.Account, App: said.App})
}

// goes opens the login in the browser and brings the tab what comes back.
func (logins *tabLoginsWay) goes(tab, origin string, asked tabLoginAsked) {
	answer := tabLoginAnswer{Ask: asked.Ask}
	defer func() { tabs.tellLogin(tab, origin, answer) }()
	verifier, challenge, err := loginVerifier()
	if err != nil {
		return
	}
	begun, err := logins.returns.Begin()
	if err != nil {
		return
	}
	address, ok := app.LoginAgainFromApp(origin, asked.Start, begun.Address, challenge)
	if !ok {
		logins.returns.Cancel(begun.ID)
		return
	}
	logins.mu.Lock()
	before := logins.under[tab]
	logins.under[tab] = tabLoginUnder{ask: asked.Ask, id: begun.ID}
	logins.mu.Unlock()
	// One begun before in the tab gives way to it.
	logins.returns.Cancel(before.id)
	if logins.returns.Open(begun.ID, address) != nil {
		logins.returns.Cancel(begun.ID)
	}
	back, _ := url.ParseQuery(logins.returns.Wait(begun.ID))
	logins.mu.Lock()
	if logins.under[tab].id == begun.ID {
		delete(logins.under, tab)
	}
	logins.mu.Unlock()
	if code := back.Get(app.LoginAgainReturnName); code != "" {
		answer.Code, answer.Verifier = code, verifier
	}
}

// ends stops waiting for a tab's login: the one its page names, or any ("").
func (logins *tabLoginsWay) ends(tab, ask string) {
	logins.mu.Lock()
	if one := logins.apps[tab]; one != nil && (ask == "" || one.ask == ask) {
		delete(logins.apps, tab)
		one.ends()
	}
	under, found := logins.under[tab]
	if found = found && (ask == "" || under.ask == ask); found {
		delete(logins.under, tab)
	}
	logins.mu.Unlock()
	if found {
		logins.returns.Cancel(under.id)
	}
}

// tellLogin gives a tab's page the answer to its login, while the tab is on
// the server it began it at.
func (t *windowTabs) tellLogin(id, origin string, answer tabLoginAnswer) {
	window := links.appWindow()
	t.mu.Lock()
	tab := t.open[id]
	there := tab != nil && tab.origin == origin && !tab.away && !tab.failed && tab.leaving == nil
	t.mu.Unlock()
	told, err := json.Marshal(answer)
	if err != nil || !there || window == nil {
		return
	}
	at, _ := json.Marshal(origin)
	detail, _ := json.Marshal(string(told))
	onMain(func() {
		tabViewRun(window, id, `if (location.origin === `+string(at)+`) window.dispatchEvent(new CustomEvent("`+tabLoginEvent+`", { detail: `+string(detail)+` }))`)
	})
}

// loginVerifier is a verifier and the challenge made from it (RFC 7636, S256).
func loginVerifier() (verifier, challenge string, err error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", "", err
	}
	verifier = base64.RawURLEncoding.EncodeToString(random)
	made := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(made[:]), nil
}
