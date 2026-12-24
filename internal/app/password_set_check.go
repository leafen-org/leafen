package app

import (
	"errors"
	"net/http"
	"time"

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
// An account its company's login or directory made (company_made_accounts.go)
// always has a way, and is asked: its company's login gone through again
// (POST /account/reauth/sso for passwordSetAction), its passkey, or a 2-step
// code from before this sign-in (twoStepStanding) — but not in the few minutes
// after its person logged in, where it has no passkey here (asksBeforeWayIn).
//
// One that signs in by the server's Google login, by its company's login
// though an administrator made it, or by its devices alone is asked to go back
// the way its person came, once those minutes have passed: that login again, a
// 2-step code, or a code mailed to its address (person_check_way_back.go) —
// the last beside a passkey too.
//
// Nothing is asked where nothing can be: an account made by its name alone,
// or one whose passkeys were all made at another address with none of those
// to go back by, chooses one as before — the password it chooses is then what
// adding a passkey asks for. Nor is anything asked of the
// sign-in that gave its account its first way in a few minutes ago (firstWays —
// the first run's screen sets a passkey and a password one after another), or
// of one that is asked for the password an administrator's new account or
// reset left its person to choose (first_password_asked.go): the
// administrator ended every sign-in it had and handed its person the way in,
// and a passkey lost is often why. A sign-in through a provider or the
// company's single sign-on isn't asked for it and may be open for long, so it
// answers the passkey as any other does. A key's call
// has no sign-in to answer a passkey's prompt from, so it sets none where one
// is asked: its person sets it in the account settings. The account hears of
// every password set by mail (account_security_notice.go), as of one changed.

// passwordSetAction is what a passkey's prompt is begun for to set a first
// password by it.
const passwordSetAction = "account.password.set"

// errPasswordSetConfirm is a first password set without the passkey, or the
// company's login, that proves it is the person.
var errPasswordSetConfirm = errors.New(errorCodePasswordSetConfirm)

// checkPasswordSet checks the person before an account's first password is
// set, outside the transaction, as a check is counted beside it. An account
// that has a password already is left to the transaction, which refuses it.
func checkPasswordSet(event *core.RequestEvent, user *core.Record, input accountPasswordSetInput) error {
	ways, err := personCheckWaysOf(event.App, user)
	if err != nil || ways.password {
		return err
	}
	sessionID := currentBrowserSessionID(event)
	ways, asks, err := ways.asksBeforeWayIn(event.App, user, sessionID, time.Now())
	if err != nil || !asks {
		return err
	}
	if asked, err := firstPasswordAsked(event.App, user.Id, sessionID, false); err != nil || asked {
		return err
	}
	given := personCheckGiven{}
	// A passkey answers for the sign-in its prompt was begun on, which a key has none of.
	if _, keyed := userKeyOf(event); !keyed {
		given.PasskeyTicket, given.PasskeyCredential = input.PasskeyTicket, input.PasskeyCredential
		given.ssoGiven = ssoGiven{input.SSOTicket, input.SSOCode, input.SSOVerifier, event.Request}
		given.MailTicket, given.MailCode = input.MailTicket, input.MailCode
		if given.Code, err = ways.codeTakenFor(event.App, user.Id, sessionID, input.Code); err != nil {
			return err
		}
	}
	if given.none() {
		return ways.unconfirmed(event.App, user.Id, sessionID, errPasswordSetConfirm)
	}
	purpose := reauthPurpose(reauthProofFor{sessionID: sessionID, action: passwordSetAction})
	return checkPersonOnce(event.App, user, ways, given, purpose)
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
				"Its person confirms it's them before this account's first password is set — by its passkey, the login it comes in by or a code — "+
					"which a logged-in browser does and a key can't: they set one in Settings → Account.")
		}
		return true, apiError(event, http.StatusForbidden, errorCodePasswordSetConfirm,
			"Confirm it's you first, by a way GET /account/reauth says the account has: passkeyTicket and passkeyCredential, the answer to the prompt "+
				"POST /account/reauth/passkey begins for "+passwordSetAction+"; or, where its company made the account, ssoTicket and ssoCode from the login "+
				"POST /account/reauth/sso begins for it, or code where codeStands; or by what wayIn names: the same login, code, or mailTicket and mailCode, "+
				"the code POST /account/reauth/mail sends.")
	case errors.Is(err, errPersonCheckRefused), errors.Is(err, errPersonCheckMissing):
		return true, reauthError(event, err)
	}
	if refused, answer := reauthMailRefused(event, err); refused {
		return true, answer
	}
	return ssoReauthRefused(event, err)
}
