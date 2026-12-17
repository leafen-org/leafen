package app

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Giving a first password to an account that has a passkey for this
// server's address asks for that passkey first, as adding another passkey and
// removing the password do (passkey_add_check.go, account_password.go): with
// a sign-in alone, whoever sat down at an open screen could choose a password
// of their own and pass with it every check that it is the person — removing
// the password, adding a passkey, the server's reset, a service's check. What
// is given is checked as every check that it is the person is
// (person_check.go): the answer to a passkey's prompt begun for this alone
// (POST /account/reauth/passkey for passwordSetAction), from this sign-in and
// once; wrong ones count with the account's others and wait as they do.
//
// Nothing is asked where nothing can be: an account made by its name alone,
// one that signs in by its provider or its devices, or one whose passkeys were
// all made at another address, chooses one as before — the password it
// chooses is then what adding a passkey asks for. Nor is anything asked of the
// sign-in that gave its account its first way in a few minutes ago (firstWays —
// the first run's screen sets a passkey and a password one after another), or
// where an administrator made the account or reset its password and asks its
// person to choose one: the administrator ended every sign-in it had and
// handed its person the way in, and a passkey lost is often why. A key's call
// has no sign-in to answer a passkey's prompt from, so it sets none where one
// is asked: its person sets it in the account settings. The account hears of
// every password set by mail (account_security_notice.go), as of one changed.

// passwordSetAction is what a passkey's prompt is begun for to set a first
// password by it.
const passwordSetAction = "account.password.set"

// errPasswordSetConfirm is a first password set without the passkey that
// proves it is the person.
var errPasswordSetConfirm = errors.New(errorCodePasswordSetConfirm)

// checkPasswordSet checks the person before an account's first password is
// set, outside the transaction, as a check is counted beside it. An account
// that has a password already is left to the transaction, which refuses it.
func checkPasswordSet(event *core.RequestEvent, user *core.Record, input accountPasswordSetInput) error {
	ways, err := personCheckWaysOf(event.App, user)
	if err != nil || ways.password || !ways.passkey {
		return err
	}
	sessionID := currentBrowserSessionID(event)
	if firstWaysOf(event.App).hold(user.Id, sessionID, time.Now()) {
		return nil
	}
	if asked, err := passwordAskedOfPerson(event.App, user.Id); err != nil || asked {
		return err
	}
	given := personCheckGiven{}
	// A passkey answers for the sign-in its prompt was begun on, which a key has none of.
	if _, keyed := userKeyOf(event); !keyed {
		given.PasskeyTicket, given.PasskeyCredential = input.PasskeyTicket, input.PasskeyCredential
	}
	if given.none() {
		return errPasswordSetConfirm
	}
	purpose := reauthPurpose(reauthProofFor{sessionID: sessionID, action: passwordSetAction})
	return checkPersonOnce(event.App, user, ways, given, purpose)
}

// passwordAskedOfPerson says an administrator made the account or reset its
// password and asks its person to choose one (administrator_account_links.go).
func passwordAskedOfPerson(app core.App, userID string) (bool, error) {
	asked := 0
	err := app.DB().NewQuery(`SELECT [[must_change_password]] FROM {{leafen_account_password_state}}
		WHERE [[owner_id]] = {:ownerId}`).Bind(dbx.Params{"ownerId": userID}).Row(&asked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return asked == 1, err
}

// passwordSetRefused answers a first password not set for what was given to
// prove it is the person; false for any other error.
func passwordSetRefused(event *core.RequestEvent, err error) (bool, error) {
	if waits, answer := answerPersonCheckWait(event, err); waits {
		return true, answer
	}
	switch {
	case errors.Is(err, errPasswordSetConfirm):
		if _, keyed := userKeyOf(event); keyed {
			return true, apiError(event, http.StatusForbidden, errorCodePasswordSetConfirm,
				"This account has a passkey for this server's address, and a password is set here only with its answer, which a logged-in browser gives "+
					"and a key can't: its person sets one in Settings → Account.")
		}
		return true, apiError(event, http.StatusForbidden, errorCodePasswordSetConfirm,
			"Confirm it's you first: send passkeyTicket and passkeyCredential, the answer to the prompt POST /account/reauth/passkey begins for "+
				passwordSetAction+" — the account has a passkey for this server's address.")
	case errors.Is(err, errPersonCheckRefused), errors.Is(err, errPersonCheckMissing):
		return true, reauthError(event, err)
	}
	return false, nil
}
