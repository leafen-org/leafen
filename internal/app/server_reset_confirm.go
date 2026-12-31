package app

import (
	"database/sql"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Before the server is reset its owner proves again it is them — by the
// account's password, by one of its passkeys on this address or by going
// through the login it comes in by again, checked as
// every such check is (person_check.go) — and types
// the server's name (server_reset.go). An account with none of them
// — the desktop app's own owner, made by a name alone — has
// nothing more to prove itself with than being signed in here, and the
// backup made before the reset brings everything back: the server's name
// typed confirms it. One with no password whose passkeys were all made at
// another address has a way to prove itself, just not here: a passkey answers
// at the one address the server goes by now, so it is told to set a password.

var (
	errServerResetNameMismatch     = errors.New(errorCodeServerResetNameMismatch)
	errServerResetPasskeyElsewhere = errors.New(errorCodeServerResetPasskeyElsewhere)
)

// serverResetPurpose is what the owner's passkey prompt is for, and
// serverResetAction what their company's login, gone through again
// (POST /account/reauth/sso), is begun for.
const (
	serverResetPurpose = "server-reset"
	serverResetAction  = "server.reset"
)

// beginServerResetPasskey starts the passkey prompt that confirms a reset.
func beginServerResetPasskey(event *core.RequestEvent) error {
	owner, ok, err := serverResetOwner(event)
	if !ok {
		return err
	}
	if refused, err := refuseWhileServerHeld(event, serverResetErases, true); refused {
		return err
	}
	ticket, options, err := beginPersonCheckPasskey(event.App, owner, serverResetPurpose)
	if errors.Is(err, errPersonCheckMissing) {
		return apiError(event, http.StatusConflict, errorCodeServerResetConfirmMissing,
			"Your account has no passkey for this server's address: confirm with your password.")
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't start the passkey prompt.", err)
	}
	// Asked for a passkey, nothing is reset yet.
	administratorRequestChangedNothing(event)
	return event.JSON(http.StatusOK, administratorServerResetPasskey{Ticket: ticket, Options: options})
}

// checkServerResetName checks the server's name as the owner typed it. It is
// the one proof of an account with neither a password nor a passkey, and
// counts as one then (person_check_count.go).
func checkServerResetName(app core.App, owner *core.Record, input administratorServerResetInput) error {
	ways, err := personCheckWaysOf(app, owner)
	if err != nil {
		return err
	}
	matches, err := serverNameTyped(app, input.Name)
	if err == nil && !matches {
		err = errServerResetNameMismatch
	}
	if ways.signedInAlone() {
		return countedPersonCheck(app, owner.Id, func() error { return err })
	}
	return err
}

// confirmServerResetOwner checks what the owner gave to prove it is them: the
// password, or the passkey prompt's answer; of an account its company made or
// linked to a login, that login gone through again or a 2-step code that stands,
// from the sign-in and the request it came with.
func confirmServerResetOwner(app core.App, owner *core.Record, input administratorServerResetInput, sessionID string, request *http.Request) error {
	ways, err := personCheckWaysOf(app, owner)
	if err != nil {
		return err
	}
	given := personCheckGiven{Password: input.Password, PasskeyTicket: input.PasskeyTicket, PasskeyCredential: input.PasskeyCredential,
		ssoGiven: ssoGiven{input.SSOTicket, input.SSOCode, input.SSOVerifier, request}}
	if given.Code, err = ways.codeTakenFor(app, owner.Id, sessionID, input.Code); err != nil {
		return err
	}
	purpose := serverResetPurpose
	if given.SSOTicket != "" {
		purpose = reauthPurpose(reauthProofFor{sessionID: sessionID, action: serverResetAction})
	}
	switch {
	case !given.none():
		return checkPerson(app, owner, ways, given, purpose)
	case ways.companyOff():
		return errSSOReauthOff
	case ways.signedInAlone():
		// The server's name typed, checked before, is its confirmation.
		return nil
	case ways.passkeyElsewhere():
		return errServerResetPasskeyElsewhere
	}
	return errPersonCheckRefused
}

// serverResetOwner is the server's owner making a request signed in, never
// with a key; ok false once it answered why not.
func serverResetOwner(event *core.RequestEvent) (*core.Record, bool, error) {
	user, ok, err := signedInPerson(event)
	if !ok {
		return nil, false, err
	}
	if err := refuseUnlessServerOwner(event.App, user.Id); err != nil {
		if errors.Is(err, errAdministratorServerOwnerOnly) {
			return nil, false, apiError(event, http.StatusForbidden, errorCodeAdministratorServerOwnerOnly,
				"Only the server's owner resets the server.")
		}
		return nil, false, apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the server's owner.", err)
	}
	return user, true, nil
}

// serverResetError answers a reset refused for what was given to confirm it.
func serverResetError(event *core.RequestEvent, err error) error {
	if waits, answer := answerPersonCheckWait(event, err); waits {
		return answer
	}
	if refused, answer := ssoReauthRefused(event, err); refused {
		return answer
	}
	switch {
	case errors.Is(err, errServerResetNameMismatch):
		return apiError(event, http.StatusBadRequest, errorCodeServerResetNameMismatch, "Type the server's name as it is shown to reset it.")
	case errors.Is(err, errPersonCheckRefused):
		return apiError(event, http.StatusForbidden, errorCodeServerResetConfirmRefused, "The password or passkey didn't confirm it's you.")
	case errors.Is(err, errPersonCheckMissing):
		return apiError(event, http.StatusConflict, errorCodeServerResetConfirmMissing,
			"Your account has no password or passkey to confirm it's you. Add one in your account settings first.")
	case errors.Is(err, errServerResetPasskeyElsewhere):
		return apiError(event, http.StatusConflict, errorCodeServerResetPasskeyElsewhere,
			"Your account's passkeys were made for an address this server doesn't go by now, and can't be used. Set a password in your account settings, then confirm with it.")
	case errors.Is(err, sql.ErrNoRows):
		return apiError(event, http.StatusForbidden, errorCodeServerResetConfirmRefused, "The password or passkey didn't confirm it's you.")
	}
	return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't confirm the reset.", err)
}
