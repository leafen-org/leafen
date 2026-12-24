package app

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/signinreturn"
)

// A sign-in at an outside service stays with the browser it was started in
// (internal/signinreturn): the service a person connects, an app's outside
// login, a trial of a company's login, and — by its completion code — a login
// to Leafen itself through a provider or a company. Without it one member
// could send another the address of their own sign-in, and the other's yes at
// the service would put that account in the first one's connection; or send
// the end of their own login, which would log the other's browser in as them.

var signInReturns = signinreturn.New(time.Now)

func init() { signinreturn.ReadIn(requestLanguageCode) }

// signInStarted is a sign-in under way, as its state finds it: the return
// address its service was given, and what someone else's browser is asked.
type signInStarted struct {
	Back, PersonID string
	Question       signinreturn.Question
}

// errSignInNotUnderWay is a state no sign-in under way has: it ran out, was
// used, or was never one.
var errSignInNotUnderWay = errors.New("no login is under way with this state")

// markSignInStart marks the browser a start is answered to, by the service's
// page it opens next (authorize).
func markSignInStart(event *core.RequestEvent, authorize string) {
	if back, state := signInLeaving(authorize); state != "" {
		signInReturns.Mark(event.Response.Header(), event.Request, signInLanding(back), state)
	}
}

// signInLeaving is the way back and the state a service's page is opened with.
func signInLeaving(authorize string) (back, state string) {
	address, err := url.Parse(authorize)
	if err != nil {
		return "", ""
	}
	sent := address.Query()
	return sent.Get("redirect_uri"), sent.Get("state")
}

// signInLanding is where a browser sent to a return address ends up: at the
// server's address now, from an earlier one that forwards there.
func signInLanding(back string) string {
	if moved := movedResource(back); moved != "" {
		return moved
	}
	return back
}

// signInCameBack reads what a browser came back from a service with. In the
// browser the sign-in was started in it goes on at once; in any other its
// person is asked first whose Leafen it is for (asked: the page is
// answered), and goes on as they press Connect. Canceled, or come back with
// nothing under way, it goes on with no code, which ends the sign-in.
func signInCameBack(event *core.RequestEvent, started func(state string) (signInStarted, error)) (query url.Values, canceled, asked bool) {
	query = event.Request.URL.Query()
	if event.Request.Method == http.MethodPost {
		waited, connect, ok := signInReturns.Pressed(event.Response, event.Request)
		if ok && !connect {
			waited.Del("code")
		}
		return waited, ok && !connect, false
	}
	state := query.Get("state")
	if query.Get("code") == "" {
		return query, false, false
	}
	one, err := started(state)
	if err != nil {
		if !errors.Is(err, errSignInNotUnderWay) {
			event.App.Logger().Warn("leafen sign-in under way not read", "error", err)
		}
		return nil, false, false
	}
	if signInReturns.Same(event.Response.Header(), event.Request, signInLanding(one.Back), state) {
		return query, false, false
	}
	person, err := event.App.FindRecordById("users", one.PersonID)
	if err != nil {
		event.App.Logger().Warn("leafen sign-in's person not read", "person", one.PersonID, "error", err)
		return nil, false, false
	}
	question := one.Question
	question.Name, question.Email, question.Icon = person.GetString("name"), visibleAccountEmail(person.Email()), ownIconPath
	if question.Name == "" {
		question.Name, question.Email = question.Email, ""
	}
	signInReturns.Ask(event.Response, event.Request, question)
	return nil, false, true
}

// signInSite names a service by the site its sign-in page is on.
func signInSite(authorize string) string {
	if address, err := url.Parse(authorize); err == nil {
		return address.Hostname()
	}
	return ""
}

// A login through a provider or a company ends with a completion code, which
// the server's page trades for the session. The code names the browser it is
// for, so that neither the provider's answer nor the code itself logs another
// one in. An app's login has its verifier for it (auth_app_return.go), and
// one a company's portal begins was started in no browser of Leafen's.

// loginMarkPath is where a login's mark goes on an http address: the routes
// that trade completion codes.
const loginMarkPath = apiRoot + "/auth"

// MarkLoginStart marks the browser a login's start was opened in as the one
// its completion code will be for, by the login's id and its return address.
func MarkLoginStart(event *core.RequestEvent, back, id string) {
	if address, err := url.Parse(signInLanding(back)); err == nil {
		signInReturns.MarkOpened(event.Response.Header(), address.Scheme+"://"+address.Host+loginMarkPath, id)
	}
}

// LoginCodeFor is a login's completion code for the browser it was started in.
func LoginCodeFor(code, back, id string) string {
	scheme, _, _ := strings.Cut(signInLanding(back), ":")
	return code + "." + scheme + "." + id
}

// LoginStartedHere says whether the browser with a completion code is the
// one it is for.
func LoginStartedHere(request *http.Request, code string) bool {
	_, held, named := strings.Cut(code, ".")
	if !named {
		return true
	}
	scheme, id, _ := strings.Cut(held, ".")
	return signInReturns.Holds(request, scheme+"://"+request.Host+loginMarkPath, id)
}

// LoginElsewhere is what a browser hears that brings another one's code.
const LoginElsewhere = "This login was started in another browser. Log in again in this one."

// loginHopParam says a login's start came from another address of the server.
const loginHopParam = "here"

// LoginStartAt is the start's own address at the place its login comes back
// to, "" when it is there: a login begun at another address of the server —
// localhost, a LAN address — goes on from there, so that its mark is where
// its completion code is traded. It goes once, as a proxy in front may name
// the server otherwise.
func LoginStartAt(request *http.Request, back string) string {
	address, err := url.Parse(signInLanding(back))
	query := request.URL.Query()
	if err != nil || address.Host == "" || query.Has(loginHopParam) {
		return ""
	}
	origin := address.Scheme + "://" + address.Host
	if arrival, err := requestArrivalOrigin(request); err != nil || sameAddress(arrival, origin) {
		return ""
	}
	query.Set(loginHopParam, "1")
	return origin + request.URL.EscapedPath() + "?" + query.Encode()
}
