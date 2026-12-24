package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// firstPasswordAsked says whether a sign-in is asked to choose the account's
// password before anything else, once an administrator made the account or
// reset its password, or whoever manages it asked it for a new one.
//
// A new password replaces the temporary or old one typed to sign in; a
// device that joined with a code, a passkey or a provider has typed none to
// replace (a password is a backup sign-in), and the next sign-in with the
// password asks. One nobody knows — an administrator's new account or reset
// (administrator_account_links.go) — is chosen by whichever sign-in comes
// first, the account's link's above all, but by none that has no use for it:
// a sign-in through a provider or the company's single sign-on comes back
// the same way, and an account whose company requires its single sign-on
// can't sign in by a password at all. Unasked, it still waits for a sign-in
// that needs it, and its person may set one in the account settings.
func firstPasswordAsked(app core.App, userID, sessionID string, known bool) (bool, error) {
	asked := 0
	err := app.DB().NewQuery(`SELECT [[must_change_password]] FROM {{leafen_account_password_state}}
		WHERE [[owner_id]] = {:ownerId}`).Bind(dbx.Params{"ownerId": userID}).Row(&asked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil || asked != 1 {
		return false, err
	}
	method, err := browserSessionSignInMethod(app, sessionID, userID)
	if err != nil {
		return false, err
	}
	if known {
		return method == "" || method == samlAuthenticationMethodPassword, nil
	}
	if method == samlAuthenticationMethodSAML || method == samlAuthenticationMethodOAuth {
		return false, nil
	}
	return passwordSignsIn(app, userID)
}

// passwordStepAsked says whether a sign-in of an account whose password no
// one knows is held to choosing it before anything else: as an administrator
// left it to be chosen, or as its organization's login rule asks
// (account_two_step_enrolment.go).
func passwordStepAsked(app core.App, userID, sessionID string) (bool, error) {
	if asked, err := firstPasswordAsked(app, userID, sessionID, false); err != nil || asked {
		return asked, err
	}
	method, err := browserSessionSignInMethod(app, sessionID, userID)
	if err != nil {
		return false, err
	}
	steps, err := organizationSignInRuleSteps(app, method, sessionID, userID)
	return steps.Password, err
}
