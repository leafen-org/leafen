package v3

import (
	"net/http"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// The admin console opens to an administrator who proved lately that it is
// them — by signing in, or on being asked (account.Checks.TakeReauthToOpen) —
// and stays open an hour from then, whatever else they are signed in to stays: an hour
// that can't be set longer. It is the console of a sign-in: a browser left
// signed in opens the drive to whoever sits at it, not the organization, and so
// does an app or a device it has just been carried on to: that one's hour is
// the hour of the sign-in it came from (account.Session's Proved). An
// account with no way to prove it but being signed in has nothing to be asked,
// and goes in. A connection's key has no console; what it may do there is asked
// of its person, as everywhere (agent_asks.go). What can't be undone in there
// takes a proof of its own (console_final.go).

// consoleKept is how long the console stays open once its person proved it
// is them, and consoleAction what they prove it for.
const (
	consoleKept   = time.Hour
	consoleAction = "drive.console.open"
)

// consoles are the sign-ins the console is open on, until when. The server
// starting anew asks again.
type consoles struct {
	mutex sync.Mutex
	until map[string]time.Time
}

func (open *consoles) has(session string, now time.Time) bool {
	open.mutex.Lock()
	defer open.mutex.Unlock()
	return now.Before(open.until[session])
}

func (open *consoles) keep(session string, now, until time.Time) {
	open.mutex.Lock()
	defer open.mutex.Unlock()
	if open.until == nil {
		open.until = map[string]time.Time{}
	}
	for each, ends := range open.until {
		if !now.Before(ends) {
			delete(open.until, each)
		}
	}
	open.until[session] = until
}

// ConsoleOpen says whether the console is open for a request of it, and
// answers the request where its person is to prove it is them first. The
// proof comes with the request sent again.
func (api *API) ConsoleOpen(response http.ResponseWriter, request *http.Request) bool {
	identity, _ := account.FromRequest(request)
	if identity.SessionID == "" || identity.App.ID != "" || api.checks.TakeReauthToOpen == nil {
		return true
	}
	ctx, now := request.Context(), time.Now()
	if api.consoles.has(identity.SessionID, now) {
		return true
	}
	// Whoever doesn't run the organization is told so, not asked.
	if runs, err := api.administers(ctx, identity.UserID); err != nil || !runs {
		return true
	}
	if api.checks.Sessions != nil {
		if sessions, err := api.checks.Sessions(ctx, identity, identity.UserID); err == nil {
			for _, each := range sessions {
				if until := each.Proved.Add(consoleKept); each.ID == identity.SessionID && now.Before(until) {
					api.consoles.keep(identity.SessionID, now, until)
					return true
				}
			}
		}
	}
	if err := api.checks.TakeReauthToOpen(request, consoleAction); err != nil {
		writeError(response, http.StatusForbidden, account.ReauthRequired, "Confirm it's you to open the admin console.")
		return false
	}
	api.consoles.keep(identity.SessionID, now, now.Add(consoleKept))
	return true
}

// ConsolePath answers once the console is open, so that a screen opens it
// with one request before it asks for all it shows (console.open,
// contracts/drive-console-wire.json).
const ConsolePath = consoleOpenPath

func (api *API) console(response http.ResponseWriter, _ *http.Request, _ member) {
	writeJSON(response, http.StatusOK, written(consoleWire{Kind: "drive#console"}))
}
