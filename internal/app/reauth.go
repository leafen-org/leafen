package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A service beside the documents has its person prove again that it is them
// right before what can't be taken back (account.Checks.TakeReauth), or to go
// into a place that holds a whole organization (TakeReauthToOpen). The
// person proves it here, to the server, on the screen the services share:
// with what their account has, as the owner of the server does to reset it
// (person_check.go) — an account its company made, and one linked to Google's
// login or a company's with nothing else to prove itself with, by going
// through that login again (reauth_sso.go). An account with nothing more than
// being signed in types the server's name before what can't be taken back,
// as that owner does, and goes into a place unasked: the name is written
// where it is asked, and proves nothing being signed in doesn't. One with
// nothing but the login it is linked to goes into a place unasked as well: an
// app's window over a service has no way to that login, and would keep its
// person out of where they go every day. What they
// get is a proof for the one action it named, from the sign-in it was made
// on, good once within five minutes (reauth_proofs.go), which the service
// takes as it acts. No key proves anything here: an agent's request waits
// for its person instead.

const reauthPath = "/account/reauth"

// reauthBodyLimit holds a passkey prompt's ticket and its answer.
const reauthBodyLimit = 64 << 10

var (
	errReauthNameMismatch     = errors.New(errorCodeReauthNameMismatch)
	errReauthPasskeyElsewhere = errors.New(errorCodeReauthPasskeyElsewhere)
	// errReauthLoginAsked is the server's name typed for an account that
	// confirms with the login it comes in by: an app older than the server
	// asks for the name yet. It is answered by a code such an app has words for.
	errReauthLoginAsked = errors.New("the login this account comes in by is asked for, not the server's name")
)

func registerReauthRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+reauthPath, readReauth)
	event.Router.POST(apiRoot+reauthPath, confirmReauth).Bind(requestBodyLimit(reauthBodyLimit))
	event.Router.POST(apiRoot+reauthPath+"/passkey", beginReauthPasskey).Bind(requestBodyLimit(reauthBodyLimit))
	event.Router.POST(apiRoot+reauthPath+"/sso", beginReauthSSO).Bind(requestBodyLimit(reauthBodyLimit))
	event.Router.POST(apiRoot+reauthPath+"/mail", sendReauthMail).Bind(requestBodyLimit(reauthBodyLimit))
	event.Router.GET(apiRoot+reauthSSOStartPath, startReauthSSO)
}

// reauthByName says the account has nothing to prove itself with but being
// signed in here, so the server's name typed is its answer before what can't
// be taken back.
func reauthByName(ways personCheckWays) bool { return ways.signedInAlone() && !ways.code }

// opensUnasked says going into a place asks the account nothing: it has
// nothing to prove itself with but being signed in here and, at most, the
// login it is linked to.
func opensUnasked(ways personCheckWays) bool {
	return ways.nothingOfItsOwn() && !ways.code && !ways.codeLate
}

// reauthPurpose is what a passkey prompt begun here is for: one action from
// one sign-in, apart from what the server's own screens ask it for.
func reauthPurpose(key reauthProofFor) string {
	return "reauth\x00" + key.sessionID + "\x00" + key.action
}

// readReauth is the ways the person signed in can prove it is them here, and
// the server's name: to type where there is no other, and wherever it is given
// going into a place asks nothing. wayIn is apart from them: what else the account settings ask
// for before a first password or passkey, and no service takes.
func readReauth(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	ways, err := personCheckWaysFrom(event.App, user, currentBrowserSessionID(event))
	if err != nil {
		return reauthError(event, err)
	}
	state := accountReauthState{Password: ways.password, Passkey: ways.passkey, Code: ways.code,
		PasskeyElsewhere: ways.passkeyElsewhere() && !ways.code, SSO: ways.sso, SSOOff: ways.companyOff()}
	if ways.linked() {
		state.Login = ways.login.wayIn()
	}
	if state.WayIn, err = wayInOf(event.App, user, ways, currentBrowserSessionID(event)); err != nil {
		return reauthError(event, err)
	}
	if ways.sso || state.WayIn != nil && state.WayIn.Login != "" {
		// The company sends people back to the server's own address, where alone a browser takes what it brings.
		if state.SSOOrigin, err = publicServerOrigin(event.Request); err != nil {
			return reauthError(event, err)
		}
	}
	if ways.companyMade || ways.sso {
		// What to do where that login doesn't answer, or is off, is an administrator's own to do.
		if state.Administrator, err = isAdministrator(event.App, user.Id); err != nil {
			return reauthError(event, err)
		}
	}
	if ways.companyMade && ways.code {
		standing, err := twoStepStandingOf(event.App, user.Id, currentBrowserSessionID(event))
		if err != nil {
			return reauthError(event, err)
		}
		state.CodeStands = standing.Stands
		// Its code confirms it to a service, being all it has, but gives the account no way in.
		state.SSOOff = !ways.sso && !ways.passkey && !standing.Stands
	}
	if opensUnasked(ways) {
		settings, err := loadAdministratorSettings(event.App)
		if err != nil {
			return reauthError(event, err)
		}
		// dropped read: the language the name is written in only; unread, English
		language, _ := serverTextLanguage(event.App, user.Id, event.Request)
		state.ServerName = serverDisplayNameIn(language, settings.ServerName, settings.ServerAlias)
	}
	return event.JSON(http.StatusOK, state)
}

// reauthFor is the action a request names, from the sign-in it came with;
// ok false once it answered why not.
func reauthFor(event *core.RequestEvent, action string) (*core.Record, reauthProofFor, bool, error) {
	user, ok, err := signedInPerson(event)
	if !ok {
		return nil, reauthProofFor{}, false, err
	}
	key := reauthProofFor{sessionID: currentBrowserSessionID(event), action: action}
	if key.sessionID == "" {
		return nil, key, false, apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	if !reauthActionPattern.MatchString(action) {
		return nil, key, false, apiError(event, http.StatusBadRequest, errorCodeInvalidInput,
			"Send action, the name of what the proof is for, in letters, digits and . : _ / -, 160 at most.")
	}
	return user, key, true, nil
}

// beginReauthPasskey starts the passkey prompt that proves it is them for
// one action.
func beginReauthPasskey(event *core.RequestEvent) error {
	input := accountReauthPasskeyInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check what was sent to start the passkey prompt.", bodyRefusalReason("passkey prompt", err)))
	}
	user, key, ok, err := reauthFor(event, input.Action)
	if !ok {
		return err
	}
	ticket, options, err := beginPersonCheckPasskey(event.App, user, reauthPurpose(key))
	if err != nil {
		return reauthError(event, err)
	}
	return event.JSON(http.StatusOK, passkeyCeremonyResponse{Ticket: ticket, Options: options})
}

// confirmReauth checks what the person gave and answers the proof of it.
func confirmReauth(event *core.RequestEvent) error {
	input := accountReauthInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check what was sent to confirm it's you.", bodyRefusalReason("confirmation", err)))
	}
	user, key, ok, err := reauthFor(event, input.Action)
	if !ok {
		return err
	}
	if err := checkReauth(event, user, key, input); err != nil {
		return reauthError(event, err)
	}
	proof, ends := reauthProofsOf(event.App).give(user.Id, key, reauthNow())
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, accountReauthProof{Proof: proof, ExpiresAt: ends.UTC().Format(time.RFC3339Nano)})
}

func checkReauth(event *core.RequestEvent, user *core.Record, key reauthProofFor, input accountReauthInput) error {
	app := event.App
	ways, err := personCheckWaysFrom(app, user, key.sessionID)
	if err != nil {
		return err
	}
	given := personCheckGiven{Password: input.Password, Code: input.Code, PasskeyTicket: input.PasskeyTicket, PasskeyCredential: input.PasskeyCredential,
		ssoGiven: ssoGiven{input.SSOTicket, input.SSOCode, input.SSOVerifier, event.Request}}
	switch {
	case !given.none():
		return checkPersonOnce(app, user, ways, given, reauthPurpose(key))
	case reauthByName(ways):
		return countedPersonCheck(app, user.Id, func() error {
			if matches, err := serverNameTyped(app, input.ServerName); err != nil || matches {
				return err
			}
			return errReauthNameMismatch
		})
	case ways.companyOff():
		return errSSOReauthOff
	case ways.passkeyElsewhere() && !ways.code:
		return errReauthPasskeyElsewhere
	case input.ServerName != "":
		return errReauthLoginAsked
	}
	return errPersonCheckRefused
}

// checkPersonOnce is checkPerson where a passkey prompt's answer proves it
// once, whatever comes of it, as a company's login always does.
func checkPersonOnce(app core.App, user *core.Record, ways personCheckWays, given personCheckGiven, purpose string) error {
	if given.SSOTicket == "" && given.PasskeyTicket != "" {
		ticket, session, err := openPersonCheckTicket(app, user, given.PasskeyTicket, purpose)
		if err != nil {
			return err
		}
		if !reauthProofsOf(app).spend(ticket.ID, session.Expires, time.Now()) {
			return errPersonCheckRefused
		}
	}
	return checkPerson(app, user, ways, given, purpose)
}

// takeReauth takes the proof a service's request carries for an action
// (account.Checks.TakeReauth).
func takeReauth(app core.App, request *http.Request, action string) error {
	identity, ok := account.FromRequest(request)
	switch {
	case !ok:
		return account.ErrReauthRequired
	case identity.Key():
		// A key proves nothing: its person was asked about this very request.
		if identity.AppYes {
			return nil
		}
		return account.ErrReauthRequired
	case identity.SessionID == "":
		return account.ErrReauthRequired
	}
	key := reauthProofFor{sessionID: identity.SessionID, action: action}
	if !reauthProofsOf(app).take(identity.UserID, key, strings.TrimSpace(request.Header.Get(account.ReauthHeader)), reauthNow()) {
		return account.ErrReauthRequired
	}
	return nil
}

// takeReauthToOpen takes the proof a service's request carries for going
// into a place (account.Checks.TakeReauthToOpen): none from a person's own
// sign-in whose account has nothing to prove itself with — the screen asks
// it nothing either (readReauth's ServerName says so) —, and as takeReauth
// otherwise, where its ways can't be read too.
func takeReauthToOpen(app core.App, request *http.Request, action string) error {
	identity, ok := account.FromRequest(request)
	if ok && !identity.Key() && identity.App.ID == "" && identity.SessionID != "" {
		// dropped read: the narrower side; unread, the person is asked for a proof
		if user, err := app.FindRecordById("users", identity.UserID); err == nil {
			// dropped read: the narrower side; unread, the person is asked for a proof
			if ways, err := personCheckWaysOf(app, user); err == nil && opensUnasked(ways) {
				return nil
			}
		}
	}
	return takeReauth(app, request, action)
}

// reauthError answers a check refused for what was given.
func reauthError(event *core.RequestEvent, err error) error {
	if waits, answer := answerPersonCheckWait(event, err); waits {
		return answer
	}
	switch {
	case errors.Is(err, errPersonCheckRefused):
		return apiError(event, http.StatusForbidden, errorCodeReauthRefused, "The password, code or passkey didn't confirm it's you.")
	case errors.Is(err, errPersonCheckMissing):
		return apiError(event, http.StatusConflict, errorCodeReauthWayMissing,
			"Your account has no such way to confirm here: confirm another way GET /account/reauth says.")
	case errors.Is(err, errReauthNameMismatch):
		return apiError(event, http.StatusForbidden, errorCodeReauthNameMismatch, "Type the server's name as it is shown.")
	case errors.Is(err, errReauthLoginAsked):
		return apiError(event, http.StatusConflict, errorCodeReauthFailed,
			"This account confirms with the login it comes in by (sso in GET /account/reauth), not the server's name. An app that asks for the name is older than the server: update it, or open Leafen in a browser.")
	case errors.Is(err, errReauthPasskeyElsewhere):
		return apiError(event, http.StatusConflict, errorCodeReauthPasskeyElsewhere,
			"Your account's passkeys were made for an address this server doesn't go by now, and can't be used. Set a password in your account settings, then confirm with it.")
	}
	if refused, answer := ssoReauthRefused(event, err); refused {
		return answer
	}
	if refused, answer := reauthMailRefused(event, err); refused {
		return answer
	}
	return apiErrorFrom(event, http.StatusInternalServerError, errorCodeReauthFailed, "Couldn't check that it's you.", err)
}
