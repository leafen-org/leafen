package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"leafen.org/leafen/internal/account"
)

// What the admin console does that can't be undone — a unit, a rule or a
// label deleted, a hold taken off, the trust rules turned off — takes its
// person's proof that it is them each time, right before it is done
// (account.Checks.TakeReauth), as a workspace deleted for good does: with
// their password, a passkey or a 2-step code, or the server's name typed by
// an account with none of them. What can be brought back — a shared drive
// deleted, a matter deleted — and what only changes a setting go on as the
// console is open. Which is which is the one list an agent's question is
// worded by (organizationAsks, final): an agent's request goes on by its
// person's yes to that very request, asked each time on any connection.
//
// The refusal names the action its proof is to be made for (reauthAction),
// so a screen, or a program signed in as a person, asks for that one and
// sends the request again with it.

// reauthActionForm is the form of an action's name a proof is made for
// (account.Checks.TakeReauth).
var reauthActionForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:_/-]{0,159}$`)

// finalProbe finds a request's final action: it takes the place of a
// response, which the router hands the route's function; none is written.
type finalProbe struct {
	ask    organizationAsk
	id     string
	routed bool
}

func (*finalProbe) Header() http.Header             { return http.Header{} }
func (*finalProbe) Write(bytes []byte) (int, error) { return len(bytes), nil }
func (*finalProbe) WriteHeader(int)                 {}

// finalRoutes are the organization's routes that can't be undone, each
// always (final) or by what it sends (finalWhen).
var finalRoutes = func() *http.ServeMux {
	routes := http.NewServeMux()
	for pattern, ask := range organizationAsks {
		if !ask.final && ask.finalWhen == nil {
			continue
		}
		routes.HandleFunc(pattern, func(response http.ResponseWriter, request *http.Request) {
			probe := response.(*finalProbe)
			probe.ask, probe.routed = ask, true
			probe.id = strings.Trim(request.PathValue("matter")+"/"+request.PathValue("id")+request.PathValue("path"), "/")
		})
	}
	return routes
}()

// finalAction is the action a request of the console that can't be undone
// names for its proof — "drive.console.deletesUnit:id:03ph8a2z" —, "" for
// one that can be. An ID that a name can't hold goes by its digest. One told
// by what it sends (finalWhen) is told as its route will read it
// (sent_body.go), or refused where it can't be.
func finalAction(request *http.Request) (string, error) {
	probe := &finalProbe{}
	// The router marks the request it routes: a copy keeps the route's own.
	finalRoutes.ServeHTTP(probe, request.Clone(request.Context()))
	if !probe.routed {
		return "", nil
	}
	if probe.ask.finalWhen != nil {
		sent, err := peekSent(request)
		if err != nil {
			return "", err
		}
		if !probe.ask.finalWhen(sent) {
			return "", nil
		}
	}
	action := "drive.console." + strings.TrimPrefix(probe.ask.word, "org.")
	if probe.id == "" {
		return action, nil
	}
	if named := action + ":" + probe.id; reauthActionForm.MatchString(named) {
		return named, nil
	}
	sum := sha256.Sum256([]byte(probe.id))
	return action + ":" + hex.EncodeToString(sum[:12]), nil
}

// ConsoleLets says whether a request of the console goes on, and answers it
// where it doesn't: the console is open for it (ConsoleOpen), and what it does
// that can't be undone comes with its proof. The directory's routes and the
// drive's own for administrators (admin) let each request in here once: a
// proof is good once.
func (api *API) ConsoleLets(response http.ResponseWriter, request *http.Request) bool {
	if !api.ConsoleOpen(response, request) {
		return false
	}
	action, unread := finalAction(request)
	if unread == nil && action == "" || api.checks.TakeReauth == nil {
		return true
	}
	// Whoever doesn't run the organization is told so by the route, not asked.
	identity, _ := account.FromRequest(request)
	if runs, err := api.administers(request.Context(), identity.UserID); err != nil || !runs {
		return true
	}
	if unread != nil {
		writeFailure(response, unread)
		return false
	}
	if err := api.checks.TakeReauth(request, action); err != nil {
		const message = "Confirm it's you to do this: it can't be undone."
		writeJSON(response, http.StatusForbidden, written(errorResponseWire{Error: errorBodyWire{
			Code: http.StatusForbidden, Message: message,
			Errors:             []errorItemWire{{Domain: "global", Reason: account.ReauthRequired, Message: message}},
			LeafenReauthAction: action,
		}}))
		return false
	}
	return true
}
