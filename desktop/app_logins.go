//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/signinreturn"
)

// A login of an installed app's at an outside service, by the registration
// the app carries (internal/platform/oauth_begun.go), comes back to the
// person's own computer: this app opens it in the computer's browser, listens
// where it comes back to, and gives what came to the page that asked, which
// brings it to its server.
//
// The server that page is on makes the login, and has the account once it has
// that answer: one that means ill could begin one its person never asked for,
// at a service whose page lets them through unasked. So nothing is given to a
// server before its person said so on the page the browser is left at, which
// the app draws: it names the server by the address the app knows it at, and
// nothing the server says. This computer's own Leafen isn't asked about, and
// another is till a login was connected there, for each account there.
//
//   - The app opens the server's own start of such a login and nothing else
//     (signinreturn.AppLogin), and listens at that login's own path.
//   - What comes back is its login's by the state in it, and taken once.
//   - Yes is a press on that page: a form it alone has the value of, sent from
//     itself, and not in the first moment it shows. No address says it.
//   - Closed unanswered, what came is let go of, and nothing is remembered.
//     Nor is a yes to a login that wasn't connected after all.

const (
	// appLoginStands is how long a login waits for its person.
	appLoginStands = 10 * time.Minute
	// askedStandsBefore is how long the question shows before a press on it
	// counts: one meant for the page before it is no answer.
	askedStandsBefore = 700 * time.Millisecond
	// appLoginTells is the most the browser waits for the page to say what
	// came of a login.
	appLoginTells = 20 * time.Second
	// mostAppLogins is how many logins are listened for at once: a page may
	// ask for one after another.
	mostAppLogins = 24
)

// appLoginWait is one login gone through.
type appLoginWait struct {
	login        signinreturn.AppLogin
	origin, user string
	// asks says its person says first whether the server gets it.
	asks   bool
	port   int
	server *http.Server

	mu sync.Mutex
	// query is what came back, held until it is given: once is the value the
	// question's form has, and shown when that was drawn.
	query, once string
	shown       time.Time
	state       appLoginState
	given       chan string
	told        chan signinreturn.AppLoginCame
	// came is what the page said, kept for the browser reading its page again.
	came *signinreturn.AppLoginCame
}

type appLoginState int

const (
	appLoginWaits appLoginState = iota
	appLoginAsks
	appLoginGiven
	appLoginLetBe
)

// goThroughAppLogin opens a login at a server's page's word, and answers what
// it came back with, "" for nothing: until ctx ends, or its time is over. The
// page's word on what came of it goes to tell.
func goThroughAppLogin(ctx context.Context, origin, user string, login signinreturn.AppLogin) (query string, tell func(signinreturn.AppLoginCame)) {
	return appLoginBy(ctx, origin, user, login, func(address string) error { return application.Get().Browser.OpenURL(address) })
}

// appLoginBy is goThroughAppLogin with what opens an address in the browser.
func appLoginBy(ctx context.Context, origin, user string, login signinreturn.AppLogin, opens func(string) error) (query string, tell func(signinreturn.AppLoginCame)) {
	none := func(signinreturn.AppLoginCame) {}
	if !login.Goes() || origin == "" {
		return "", none
	}
	listeners, port, err := listenAtLoopback(login.Host)
	if err != nil {
		return "", none
	}
	wait := &appLoginWait{login: login, origin: origin, user: user, port: port, asks: !ownServerAt(origin) && !appLoginServers.remembers(origin, user),
		given: make(chan string, 1), told: make(chan signinreturn.AppLoginCame, 1)}
	wait.server = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: wait}
	if !appLoginsHeard.hears(wait) {
		for _, listener := range listeners {
			_ = listener.Close()
		}
		return "", none
	}
	for _, listener := range listeners {
		go func() { _ = wait.server.Serve(listener) }()
	}
	// The browser may come back late, or read its page again: it is answered for as long as the login would have stood.
	time.AfterFunc(appLoginStands+appLoginTells, func() { appLoginsHeard.over(wait) })
	if err := opens(login.Address(origin, port)); err != nil {
		appLoginsHeard.over(wait)
		return "", none
	}
	timer := time.NewTimer(appLoginStands)
	defer timer.Stop()
	select {
	case query = <-wait.given:
	case <-ctx.Done():
		wait.letBe()
	case <-timer.C:
		wait.letBe()
	}
	return query, func(came signinreturn.AppLoginCame) {
		// Said yes to and connected: the question said that it isn't asked again then, and not after one that failed.
		if wait.asks && query != "" && came.Connected && !came.Held {
			appLoginServers.remember(origin, user)
		}
		select {
		case wait.told <- came:
		default:
		}
	}
}

// heardLogins are the logins listened for, the oldest first.
type heardLogins struct {
	mu  sync.Mutex
	all []*appLoginWait
}

var appLoginsHeard heardLogins

// hears takes one more: past the most, in place of the oldest that is over,
// whose browser then finds no one there; where all still wait, it isn't taken.
func (heard *heardLogins) hears(wait *appLoginWait) bool {
	heard.mu.Lock()
	defer heard.mu.Unlock()
	if len(heard.all) >= mostAppLogins {
		at := slices.IndexFunc(heard.all, (*appLoginWait).isOver)
		if at < 0 {
			return false
		}
		_ = heard.all[at].server.Close()
		heard.all = slices.Delete(heard.all, at, at+1)
	}
	heard.all = append(heard.all, wait)
	return true
}

func (heard *heardLogins) over(wait *appLoginWait) {
	heard.mu.Lock()
	defer heard.mu.Unlock()
	heard.all = slices.DeleteFunc(heard.all, func(each *appLoginWait) bool { return each == wait })
	_ = wait.server.Close()
}

func (wait *appLoginWait) isOver() bool {
	wait.mu.Lock()
	defer wait.mu.Unlock()
	return wait.state == appLoginGiven || wait.state == appLoginLetBe
}

// listenAtLoopback listens at one port of this computer, by both addresses
// its name leads to: where another program had the port at one of them, a
// browser that tried that first would give it the answer.
func listenAtLoopback(host string) ([]net.Listener, int, error) {
	for range 20 {
		first, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return nil, 0, err
		}
		port := first.Addr().(*net.TCPAddr).Port
		if host != "localhost" {
			return []net.Listener{first}, port, nil
		}
		second, err := net.ListenTCP("tcp6", &net.TCPAddr{IP: net.IPv6loopback, Port: port})
		if err == nil {
			return []net.Listener{first, second}, port, nil
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			// A computer without that address leads no browser there.
			return []net.Listener{first}, port, nil
		}
		_ = first.Close()
	}
	return nil, 0, errors.New("no port is free at both of this computer's addresses")
}

// letBe ends a login its person gave up, or whose time is over: what came is let go of.
func (wait *appLoginWait) letBe() {
	wait.mu.Lock()
	defer wait.mu.Unlock()
	if wait.state != appLoginGiven {
		wait.state, wait.query, wait.once = appLoginLetBe, "", ""
	}
}

// ServeHTTP answers the browser that comes back.
func (wait *appLoginWait) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	here := net.JoinHostPort(wait.login.Host, itoa(wait.port))
	if request.Host != here || request.URL.Path != wait.login.Path {
		http.NotFound(response, request)
		return
	}
	switch request.Method {
	case http.MethodGet:
		wait.comesBack(response, request)
	case http.MethodPost:
		wait.answered(response, request, "http://"+here)
	default:
		http.NotFound(response, request)
	}
}

// comesBack takes what the browser came back with, if it is this login's.
func (wait *appLoginWait) comesBack(response http.ResponseWriter, request *http.Request) {
	if !wait.login.ComesBack(request.URL.Query()) {
		http.NotFound(response, request)
		return
	}
	wait.mu.Lock()
	switch {
	case wait.state == appLoginWaits && !wait.asks:
		wait.state = appLoginGiven
		wait.given <- request.URL.RawQuery
	case wait.state == appLoginWaits, wait.state == appLoginAsks:
		// Read again, the question is the same, so the one shown first still takes its press.
		if wait.state == appLoginWaits {
			wait.state, wait.query, wait.once = appLoginAsks, request.URL.RawQuery, onceValue()
		}
		wait.shown = time.Now()
		once := wait.once
		wait.mu.Unlock()
		signinreturn.AskServer(response, request, wait.origin, once)
		return
	}
	wait.mu.Unlock()
	wait.says(response, request)
}

// answered takes the press on the question.
func (wait *appLoginWait) answered(response http.ResponseWriter, request *http.Request, here string) {
	request.Body = http.MaxBytesReader(response, request.Body, 4096)
	// The page itself sent it: no other page's form, and no request of a program's that names none.
	if request.Header.Get("Origin") != here || request.Header.Get("Sec-Fetch-Site") != "" && request.Header.Get("Sec-Fetch-Site") != "same-origin" ||
		request.URL.RawQuery != "" || request.ParseForm() != nil {
		http.NotFound(response, request)
		return
	}
	once, yes := request.PostForm.Get("once"), request.PostForm.Get("answer") == "connect"
	wait.mu.Lock()
	if wait.state != appLoginAsks || wait.once == "" || subtle.ConstantTimeCompare([]byte(once), []byte(wait.once)) != 1 {
		wait.mu.Unlock()
		http.NotFound(response, request)
		return
	}
	switch {
	case !yes:
		wait.state, wait.query, wait.once = appLoginLetBe, "", ""
		wait.given <- ""
	case time.Since(wait.shown) < askedStandsBefore:
		// Too soon to have been read: it is asked again.
		wait.once, wait.shown = onceValue(), time.Now()
		again := wait.once
		wait.mu.Unlock()
		signinreturn.AskServer(response, request, wait.origin, again)
		return
	default:
		query := wait.query
		wait.state, wait.query, wait.once = appLoginGiven, "", ""
		wait.given <- query
	}
	wait.mu.Unlock()
	wait.says(response, request)
}

// says tells the browser what came of the login: which server has it, by the
// address the app knows, and the account and the app as that server says them.
func (wait *appLoginWait) says(response http.ResponseWriter, request *http.Request) {
	wait.mu.Lock()
	letBe := wait.state == appLoginLetBe
	wait.mu.Unlock()
	if letBe {
		signinreturn.TellServer(response, request, wait.origin, nil)
		return
	}
	came := wait.cameOf(request.Context())
	signinreturn.TellServer(response, request, wait.origin, &came)
}

func (wait *appLoginWait) cameOf(ctx context.Context) signinreturn.AppLoginCame {
	wait.mu.Lock()
	known := wait.came
	wait.mu.Unlock()
	if known != nil {
		return *known
	}
	timer := time.NewTimer(appLoginTells)
	defer timer.Stop()
	came := signinreturn.AppLoginCame{}
	select {
	case came = <-wait.told:
	case <-timer.C:
	case <-ctx.Done():
		return came
	}
	wait.mu.Lock()
	wait.came = &came
	wait.mu.Unlock()
	return came
}

func onceValue() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // It never fails: the program ends where it would.
	return base64.RawURLEncoding.EncodeToString(raw)
}

// ownServerAt says whether an address is the app's own server's, on this computer.
func ownServerAt(origin string) bool {
	own := menuBarOrigin(localProfile)
	at, err := url.Parse(origin)
	return own != "" && own == origin && err == nil && (at.Hostname() == "127.0.0.1" || at.Hostname() == "localhost" || at.Hostname() == "::1")
}
