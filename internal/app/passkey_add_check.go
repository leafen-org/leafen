package app

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Adding a passkey to an account that has a way to prove it is its person
// here — its password, or a passkey for this server's address — asks for one
// of them first, as removing the password does (account_password.go): with a
// sign-in alone, whoever sat down at an open screen could add a passkey of
// their own, remove the password with it and choose theirs. What is given is
// checked as every check that it is the person is (person_check.go): the
// password in use, or the answer to a passkey's prompt begun for this alone
// (POST /account/reauth/passkey for passkeyAddAction), from this sign-in and
// once; wrong ones count with the account's others and wait as they do. An
// account its company made (company_made_accounts.go), whose password no one
// knows, is asked for its company's login gone through again
// (POST /account/reauth/sso), a passkey of its own, or a 2-step code from
// before this sign-in (twoStepStanding), once a few minutes have passed since
// its person logged in (asksBeforeWayIn). So is one with neither a password
// nor a passkey here whose person can go back the way they came: by the login
// it is linked to, a 2-step code, or a code mailed to its address
// (person_check_way_back.go).
//
// Nothing is asked where nothing can be: an account made by its name alone,
// or one with no password whose passkeys were all made at another address and
// that has none of those to go back by, adds one as before — it chooses a
// password without a current one as well.
// Nor is anything asked for a few minutes after a sign-in gave its account
// its first way in (firstWays): the first run's screen sets a password and
// passkeys one after another, and whoever holds that sign-in has just chosen
// what would be asked. The account hears of every passkey added by mail
// (account_security_notice.go), as of a password changed.

// passkeyAddAction is what a passkey's prompt is begun for to add another by it.
const passkeyAddAction = "account.passkey.add"

// errPasskeyAddConfirm is a passkey added without what proves it is the person.
var errPasskeyAddConfirm = errors.New(errorCodePasskeyAddConfirm)

// checkPasskeyAdd checks the person before a passkey's prompt is begun,
// outside the transaction, as a check is counted beside it. checked false
// with no error leaves the request to the transaction unasked: a prompt this
// sign-in began already for it, given back as it is (it was asked for as it
// began), or one the transaction refuses anyway — no room left, the
// organization's SAML login, passkeys changed since they were read. The
// transaction begins nothing new unchecked.
func checkPasskeyAdd(event *core.RequestEvent, input passkeyRegistrationBeginInput) (checked bool, err error) {
	user, sessionID, err := currentPasskeyAccount(event, event.App)
	if err != nil {
		return false, err
	}
	if passkeyPromptBegun(event.App, user, sessionID, input.RequestID) {
		return false, nil
	}
	state, _, err := accountPasskeysSnapshot(event.App, user)
	if err != nil {
		return false, err
	}
	if state.SSORequired || !state.CanAdd || state.Revision != input.BaseRevision {
		return false, nil
	}
	ways, err := personCheckWaysOf(event.App, user)
	if err != nil {
		return false, err
	}
	ways, asks, err := ways.asksBeforeWayIn(event.App, user, sessionID, time.Now())
	if err != nil || !asks {
		return err == nil, err
	}
	given := personCheckGiven{Password: input.CurrentPassword, PasskeyTicket: input.PasskeyTicket, PasskeyCredential: input.PasskeyCredential,
		ssoGiven: ssoGiven{input.SSOTicket, input.SSOCode, input.SSOVerifier, event.Request}}
	if !ways.passkey {
		// Beside a passkey here a code mailed sets a first password alone: another passkey is that one's to add.
		given.MailTicket, given.MailCode = input.MailTicket, input.MailCode
	}
	if given.Code, err = ways.codeTakenFor(event.App, user.Id, sessionID, input.Code); err != nil {
		return false, err
	}
	if given.none() {
		return false, ways.unconfirmed(event.App, user.Id, sessionID, errPasskeyAddConfirm)
	}
	purpose := reauthPurpose(reauthProofFor{sessionID: sessionID, action: passkeyAddAction})
	return true, checkPersonOnce(event.App, user, ways, given, purpose)
}

// passkeyPromptBegun says whether this sign-in began the prompt of this
// request already, and it still lasts unanswered.
func passkeyPromptBegun(app core.App, user *core.Record, sessionID, requestID string) bool {
	row, err := loadPasskeyRegistration(app, user.Id)
	// dropped read: the narrower side; unread, the request is checked as a new one
	return err == nil && row.RequestID == requestID && row.SessionID == sessionID && row.CredentialID == "" &&
		row.TokenKeyHash == hashAuthMFAValue(user.TokenKey()) && row.ExpiresAt > time.Now().UTC().UnixMilli()
}

// passkeyAddRefused answers a passkey's prompt not begun for what was given
// to prove it is the person, or for anything else.
func passkeyAddRefused(event *core.RequestEvent, err error, byPassword bool) error {
	if waits, answer := answerPersonCheckWait(event, err); waits {
		return answer
	}
	if refused, answer := ssoReauthRefused(event, err); refused {
		return answer
	}
	if refused, answer := reauthMailRefused(event, err); refused {
		return answer
	}
	switch {
	case errors.Is(err, errPasskeyAddConfirm):
		return apiError(event, http.StatusForbidden, errorCodePasskeyAddConfirm,
			"Confirm it's you first: send currentPassword, the password in use now; passkeyTicket and passkeyCredential, "+
				"the answer to the prompt POST /account/reauth/passkey begins for "+passkeyAddAction+"; or, where its company made the account, "+
				"ssoTicket and ssoCode from the login POST /account/reauth/sso begins for it, or code where codeStands; or, by what wayIn names, "+
				"the same login, code, or mailTicket and mailCode, the code POST /account/reauth/mail sends "+
				"(GET /account/reauth says which the account has).")
	case !byPassword && (errors.Is(err, errPersonCheckRefused) || errors.Is(err, errPersonCheckMissing)):
		return reauthError(event, err)
	case errors.Is(err, errPersonCheckRefused):
		return apiError(event, http.StatusUnauthorized, errorCodeInvalidCredentials, "The current password is incorrect.")
	}
	return passkeyAPIError(event, err)
}

// noteFirstWay keeps that a request's sign-in gave its account its first way
// in: a password or a passkey, where it had neither here. Passkeys all made at
// another address are none: someone who has just come to the server's new one
// makes theirs there and sets a password after a single question.
func noteFirstWay(event *core.RequestEvent, userID string) {
	firstWaysOf(event.App).note(userID, currentBrowserSessionID(event), time.Now())
}

const firstWaysStoreKey = "leafen.passkeyAddFirstWays"

// firstWays are the sign-ins that gave their account its first way in, kept
// in memory as long as a proof lasts (reauth_proofs.go). A server that starts
// again holds none, and its people are asked.
type firstWays struct {
	mu   sync.Mutex
	ends map[[2]string]time.Time
}

func firstWaysOf(app core.App) *firstWays {
	return app.Store().GetOrSet(firstWaysStoreKey, func() any {
		return &firstWays{ends: map[[2]string]time.Time{}}
	}).(*firstWays)
}

// note keeps the sign-in until a proof made now would end; a key's call has none.
func (ways *firstWays) note(userID, sessionID string, now time.Time) {
	if sessionID == "" {
		return
	}
	ways.mu.Lock()
	defer ways.mu.Unlock()
	for key, ends := range ways.ends {
		if !now.Before(ends) {
			delete(ways.ends, key)
		}
	}
	ways.ends[[2]string{userID, sessionID}] = now.Add(reauthProofLifetime)
}

// hold says whether the sign-in gave its account its first way in lately.
func (ways *firstWays) hold(userID, sessionID string, now time.Time) bool {
	ways.mu.Lock()
	defer ways.mu.Unlock()
	ends, found := ways.ends[[2]string{userID, sessionID}]
	return found && now.Before(ends)
}
