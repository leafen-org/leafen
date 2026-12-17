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
// (person_check.go). An account with nothing more than being signed in types
// the server's name before what can't be taken back, as that owner does, and
// goes into a place unasked: the name is written where it is asked, and
// proves nothing being signed in doesn't. What they get is a proof for the
// one action it named, from the sign-in it was made on, good once within
// five minutes (reauth_proofs.go), which the service takes as it acts. No key
// proves anything here: an agent's request waits for its person instead.

const reauthPath = "/account/reauth"

// reauthBodyLimit holds a passkey prompt's ticket and its answer.
const reauthBodyLimit = 64 << 10

var (
	errReauthNameMismatch     = errors.New(errorCodeReauthNameMismatch)
	errReauthPasskeyElsewhere = errors.New(errorCodeReauthPasskeyElsewhere)
)

func registerReauthRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+reauthPath, readReauth)
	event.Router.POST(apiRoot+reauthPath, confirmReauth).Bind(requestBodyLimit(reauthBodyLimit))
	event.Router.POST(apiRoot+reauthPath+"/passkey", beginReauthPasskey).Bind(requestBodyLimit(reauthBodyLimit))
}

// reauthByName says the account has nothing to prove itself with but being
// signed in here, so the server's name typed is its answer before what can't
// be taken back, and going into a place asks it nothing.
func reauthByName(ways personCheckWays) bool { return ways.signedInAlone() && !ways.code }

// reauthPurpose is what a passkey prompt begun here is for: one action from
// one sign-in, apart from what the server's own screens ask it for.
func reauthPurpose(key reauthProofFor) string {
	return "reauth\x00" + key.sessionID + "\x00" + key.action
}

// readReauth is the ways the person signed in can prove it is them here, and
// the server's name to type where that is the way — where going into a place
// asks nothing.
func readReauth(event *core.RequestEvent) error {
	user, ok, err := signedInPerson(event)
	if !ok {
		return err
	}
	ways, err := personCheckWaysOf(event.App, user)
	if err != nil {
		return reauthError(event, err)
	}
	state := accountReauthState{Password: ways.password, Passkey: ways.passkey, Code: ways.code,
		PasskeyElsewhere: ways.passkeyElsewhere() && !ways.code}
	if reauthByName(ways) {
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
	if err := checkReauth(event.App, user, key, input); err != nil {
		return reauthError(event, err)
	}
	proof, ends := reauthProofsOf(event.App).give(user.Id, key, reauthNow())
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, accountReauthProof{Proof: proof, ExpiresAt: ends.UTC().Format(time.RFC3339Nano)})
}

func checkReauth(app core.App, user *core.Record, key reauthProofFor, input accountReauthInput) error {
	ways, err := personCheckWaysOf(app, user)
	if err != nil {
		return err
	}
	given := personCheckGiven{Password: input.Password, Code: input.Code, PasskeyTicket: input.PasskeyTicket, PasskeyCredential: input.PasskeyCredential}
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
	case ways.passkeyElsewhere() && !ways.code:
		return errReauthPasskeyElsewhere
	}
	return errPersonCheckRefused
}

// checkPersonOnce is checkPerson where a passkey prompt's answer proves it
// once, whatever comes of it.
func checkPersonOnce(app core.App, user *core.Record, ways personCheckWays, given personCheckGiven, purpose string) error {
	if given.PasskeyTicket != "" {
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
			if ways, err := personCheckWaysOf(app, user); err == nil && reauthByName(ways) {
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
			"Your account has no passkey for this server's address: confirm another way GET /account/reauth says.")
	case errors.Is(err, errReauthNameMismatch):
		return apiError(event, http.StatusForbidden, errorCodeReauthNameMismatch, "Type the server's name as it is shown.")
	case errors.Is(err, errReauthPasskeyElsewhere):
		return apiError(event, http.StatusConflict, errorCodeReauthPasskeyElsewhere,
			"Your account's passkeys were made at another address and can't be used here. Set a password in your account settings, or open the server at that address.")
	}
	return apiErrorFrom(event, http.StatusInternalServerError, errorCodeReauthFailed, "Couldn't check that it's you.", err)
}
