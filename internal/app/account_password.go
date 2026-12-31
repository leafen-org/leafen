package app

import (
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

var (
	errAccountPasswordCredentials = errors.New(errorCodeInvalidCredentials)
	errAccountPasswordKnown       = errors.New("the account's password is known")
)

// A password is a backup sign-in:
// one no one knows is set without a current password and ends no sign-in;
// a known one is changed with it, which ends the other sign-ins; and it can
// be forgotten again, with it or with a passkey, leaving the account to its
// devices. The person's agent
// sets, changes or forgets it too, as Leafen's own rules for a key say
// (user_key_routes.go) — the password best put in by `leafen mcp secret`,
// outside its conversation; changed by an agent, the other sign-ins end as
// they do, and no browser sign-in is made for the agent's key.
func registerAccountPasswordRoutes(event *core.ServeEvent) {
	event.Router.PUT(apiRoot+"/account/password", changeAccountPassword)
	event.Router.POST(apiRoot+"/account/password", setAccountPassword)
	event.Router.DELETE(apiRoot+"/account/password", forgetAccountPassword)
}

// setAccountPassword gives a password to an account whose person knows none,
// as a backup sign-in; the devices stay signed in. Where the account has a
// passkey for this address, its answer is asked first (password_set_check.go).
func setAccountPassword(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := accountPasswordSetInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.", bodyRefusalReason("password change", err)))
	}
	newPassword, made, ok := accountNewPassword(input.NewPassword, input.NewPasswordConfirm)
	if !ok {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.", newPasswordProblem("newPassword", "newPasswordConfirm")))
	}
	if err := checkPasswordSet(event, user, input); err != nil {
		if refused, answer := passwordSetRefused(event, err); refused {
			return answer
		}
		if storageError, ok := authStorageAPIError(event, err, "auth.password_set", "storage-read"); ok {
			return storageError
		}
		return apiError(event, http.StatusConflict, errorCodePasswordChangeFailed, "Couldn't set the password.")
	}
	if held, answer := heldBeforeKey(event, keySaysAccount, user.Id, user.Email()); held {
		return answer
	}
	password := preparePassword(event.App, "users", newPassword)
	first := false
	err := event.App.RunInTransaction(func(txApp core.App) error {
		known, err := accountPasswordKnown(txApp, user.Id)
		if err != nil {
			return err
		}
		if known {
			return errAccountPasswordKnown
		}
		// With no passkey for this address either, it is the account's first way in here (passkey_add_check.go).
		_, capability, _ := configuredPasskeyRP()
		passkeys := 0
		// dropped read: the narrower side; unread, the next passkey added asks for this password
		first = txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_passkeys}} WHERE [[user_id]] = {:user} AND [[rp_id]] = {:here}`).
			Bind(dbx.Params{"user": user.Id, "here": capability.RPID}).Row(&passkeys) == nil && passkeys == 0
		current, err := txApp.FindRecordById("users", user.Id)
		if err != nil {
			return err
		}
		if err := setPasswordKeepingSignIns(txApp, current, password); err != nil {
			return err
		}
		// An administrator's new account or reset asked its person for this
		// one (administrator_account_links.go): chosen, nothing more is asked.
		if err := clearMustChangePasswordInTransaction(txApp, current.Id); err != nil {
			return err
		}
		return markAccountPasswordKnown(txApp, current.Id)
	})
	if errors.Is(err, errAccountPasswordKnown) {
		return apiError(event, http.StatusConflict, errorCodePasswordChangeFailed, "This account has a password already: change it by PUT /account/password with currentPassword.")
	}
	if storageError, ok := authStorageAPIError(event, err, "auth.password_set", "storage-write"); ok {
		return storageError
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusConflict, errorCodePasswordChangeFailed, "Couldn't set the password.", err)
	}
	if first {
		noteFirstWay(event, user.Id)
	}
	noticeAccountSecurityChange(event, user.Id, securityChangePasswordSet, "")
	if made != nil {
		return event.JSON(http.StatusOK, accountPasswordMade{Password: *made})
	}
	return event.NoContent(http.StatusNoContent)
}

// accountPasswordMade answers the password Leafen made for its person, this
// once, beside the new sign-in of the browser that changed it.
type accountPasswordMade struct {
	*sessionResponse
	Password string `json:"password"`
}

// accountNewPassword is the new password a request gives, typed twice, or —
// both left out — the one Leafen makes for its person, answered once (so
// their agent sets one without seeing it, agent_secret_notes.go).
func accountNewPassword(newPassword, newPasswordConfirm string) (string, *string, bool) {
	if newPassword == "" && newPasswordConfirm == "" {
		password, err := newMadePassword("")
		return password, &password, err == nil
	}
	if !authPasswordAcceptable(newPassword) || newPassword != newPasswordConfirm {
		return "", nil, false
	}
	return newPassword, nil, true
}

// accountPasswordRemovalAction is what a passkey's prompt is begun for
// (POST /account/reauth/passkey) to remove the password by it.
const accountPasswordRemovalAction = "account.password.remove"

// forgetAccountPassword makes the account's password one no one knows: it
// signs in by its devices. Sign-ins already made stay until they end.
//
// It takes the password in use, as a change does, or the account's passkey:
// with a sign-in alone, whoever sat down at an open screen could remove the
// password, choose one of theirs and pass with it every check that it is the
// person. Someone who forgot it stays signed in, and gets a new one from an
// administrator's reset or the login screen's mail.
func forgetAccountPassword(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := accountPasswordRemovalInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.", bodyRefusalReason("password removal", err)))
	}
	ways, err := personCheckWaysOf(event.App, user)
	if err != nil {
		return accountPasswordRemovalError(event, err, false)
	}
	if !ways.password {
		// No one knows one: there is none to remove, and no one to ask.
		if held, err := askingNoOne(event); held {
			return err
		}
		return event.NoContent(http.StatusNoContent)
	}
	given := personCheckGiven{Password: input.CurrentPassword}
	// A passkey answers for the login its prompt was begun on, which a key has none of.
	if _, keyed := userKeyOf(event); !keyed {
		given.PasskeyTicket, given.PasskeyCredential = input.PasskeyTicket, input.PasskeyCredential
	}
	if given.none() {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.",
			"send currentPassword, the password the account has now, or — logged in, not with a key — passkeyTicket and passkeyCredential, "+
				"the answer to the prompt POST /account/reauth/passkey begins for "+accountPasswordRemovalAction))
	}
	// Removing it is confirmed on the screen: a key's call asks its person
	// first (user_key_acting_ask.go), and what it was given is checked after,
	// as its tries are counted.
	if userKeyAsksWhereItActs(event) {
		if err := personCheckWaiting(event.App, user.Id); err != nil {
			return accountPasswordRemovalError(event, err, false)
		}
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	byPasskey := given.PasskeyTicket != ""
	purpose := reauthPurpose(reauthProofFor{sessionID: currentBrowserSessionID(event), action: accountPasswordRemovalAction})
	checked := passwordCheck{hash: user.GetString(core.FieldNamePassword + ":hash"), valid: true}
	if err := checkPersonOnce(event.App, user, ways, given, purpose); err != nil {
		return accountPasswordRemovalError(event, err, byPasskey)
	}
	unknown := preparePassword(event.App, "users", security.RandomString(48))
	err = event.App.RunInTransaction(func(txApp core.App) error {
		current, err := txApp.FindRecordById("users", user.Id)
		if err != nil {
			return err
		}
		// Changed since it was checked, the one given isn't the one in use.
		if !byPasskey && !checked.holds(current, given.Password) {
			return errPersonCheckRefused
		}
		if err := setPasswordKeepingSignIns(txApp, current, unknown); err != nil {
			return err
		}
		return markAccountPasswordUnknown(txApp, current.Id)
	})
	if err != nil {
		return accountPasswordRemovalError(event, err, byPasskey)
	}
	noticeAccountSecurityChange(event, user.Id, securityChangePasswordGone, "")
	return event.NoContent(http.StatusNoContent)
}

// accountPasswordRemovalError answers a password not removed: for what was
// given to prove it is them, or for the storage.
func accountPasswordRemovalError(event *core.RequestEvent, err error, byPasskey bool) error {
	if waits, answer := answerPersonCheckWait(event, err); waits {
		return answer
	}
	switch {
	case byPasskey && (errors.Is(err, errPersonCheckRefused) || errors.Is(err, errPersonCheckMissing)):
		return reauthError(event, err)
	case errors.Is(err, errPersonCheckRefused):
		return apiError(event, http.StatusUnauthorized, errorCodeInvalidCredentials,
			"The current password is incorrect. Someone who forgot it stays logged in, and gets a new one from an administrator's reset or the login screen's mail.")
	}
	if storageError, ok := authStorageAPIError(event, err, "auth.password_removal", "storage-write"); ok {
		return storageError
	}
	return apiError(event, http.StatusConflict, errorCodePasswordChangeFailed, "Couldn't remove the password.")
}

func changeAccountPassword(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}

	input := accountPasswordChangeInput{}
	if err := event.BindBody(&input); err != nil || input.CurrentPassword == "" {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.",
			firstNonempty(requestBodyProblem("password change", err), "currentPassword is empty: the password the account has now")))
	}
	chosen, made, ok := accountNewPassword(input.NewPassword, input.NewPasswordConfirm)
	if !ok {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the password.", newPasswordProblem("newPassword", "newPasswordConfirm")))
	}

	if held, answer := heldBeforeKey(event, keySaysAccount, user.Id, user.Email()); held {
		return answer
	}
	response := sessionResponse{}
	_, keyed := userKeyOf(event)
	// A wrong current password counts by the account (person_check_count.go).
	err := countedPersonCheck(event.App, user.Id, func() (err error) {
		response, err = changeAccountPasswordWith(event, user.Id, input, chosen, keyed)
		return err
	})
	if waits, answer := answerPersonCheckWait(event, err); waits {
		return answer
	}
	if errors.Is(err, errAccountPasswordCredentials) {
		return apiError(event, http.StatusUnauthorized, errorCodeInvalidCredentials, "The current password is incorrect.")
	}
	if errors.Is(err, errSAMLRequired) {
		return browserSessionAPIError(event, err)
	}
	if err == nil && keyed {
		noticeAccountSecurityChange(event, user.Id, securityChangePassword, "")
		if made != nil {
			return event.JSON(http.StatusOK, accountPasswordMade{Password: *made})
		}
		return event.NoContent(http.StatusNoContent)
	}
	if err != nil || response.Token == "" {
		if storageError, ok := authStorageAPIError(
			event, err, "auth.password_change", "storage-write",
		); ok {
			return storageError
		}
		return apiError(event, http.StatusConflict, errorCodePasswordChangeFailed, "Couldn't change the password.")
	}
	noticeAccountSecurityChange(event, user.Id, securityChangePassword, "")
	if made != nil {
		return event.JSON(http.StatusOK, accountPasswordMade{sessionResponse: &response, Password: *made})
	}
	return event.JSON(http.StatusOK, response)
}

// changeAccountPasswordWith changes an account's password, its current one
// given: its other sign-ins end, and the browser that changed it has a new
// one, unless a key did (keyed).
func changeAccountPasswordWith(
	event *core.RequestEvent, userID string, input accountPasswordChangeInput, chosen string, keyed bool,
) (sessionResponse, error) {
	// The current password is checked, and the new one hashed, before the
	// transaction (password_outside_transaction.go).
	var currentPassword passwordCheck
	newPassword := preparedPassword{plain: chosen}
	// The account not read is the server's failure, never a wrong password.
	if current, err := event.App.FindRecordById("users", userID); storageFailure(err) {
		return sessionResponse{}, err
	} else if err == nil {
		if currentPassword = checkPassword(current, input.CurrentPassword); currentPassword.valid {
			newPassword = preparePassword(event.App, "users", chosen)
		}
	}
	response := sessionResponse{}
	err := event.App.RunInTransaction(func(txApp core.App) error {
		current, err := txApp.FindRecordById("users", userID)
		if err != nil {
			return err
		}
		if !currentPassword.holds(current, input.CurrentPassword) {
			return errAccountPasswordCredentials
		}
		newPassword.set(current)
		if err := txApp.Save(current); err != nil {
			return err
		}
		if err := markAccountPasswordKnown(txApp, current.Id); err != nil {
			return err
		}
		// The device that changed the password keeps its session's second
		// factor, and stays registered if it was (a password sign-in otherwise).
		secondFactor, err := browserSessionSecondFactor(txApp, currentBrowserSessionID(event), current.Id)
		if err != nil {
			return err
		}
		method, err := browserSessionSignInMethod(txApp, currentBrowserSessionID(event), current.Id)
		if err != nil {
			return err
		}
		if method == authSessionMethodDevice {
			// Where its organization asks for a password rather than a device,
			// the password just given is what it signs in with.
			if err := authorizeDeviceSignIn(txApp, current.Id); errors.Is(err, errDeviceSignInRestricted) {
				method = samlAuthenticationMethodPassword
			}
		} else {
			method = samlAuthenticationMethodPassword
		}
		// The list keys this device gave other servers' pages go on with its new sign-in.
		before := currentBrowserSessionID(event)
		if _, err := endSignInsAnd(txApp, `[[owner_id]] = {:ownerId}`, dbx.Params{"ownerId": current.Id}, before, ""); err != nil {
			return err
		}
		if err := clearMustChangePasswordInTransaction(txApp, current.Id); err != nil {
			return err
		}
		if keyed {
			return nil
		}
		metadata := browserSessionMetadataFromEvent(event)
		// The password in use, given just now, proves the person on a device's sign-in too.
		metadata.ProvedAt = time.Now().UTC().UnixMilli()
		response, err = issueAuthenticatedBrowserSessionInTransaction(
			txApp, current, metadata, false,
			method, "", secondFactor,
		)
		if err != nil {
			return err
		}
		return switcherKeysGoOnIn(txApp, current.Id, before, response.SessionID)
	})
	return response, err
}
