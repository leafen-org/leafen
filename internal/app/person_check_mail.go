package app

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A code mailed to an account's own address confirms its person before the
// account's first password or passkey (person_check_way_back.go), and there
// alone: no service takes it, nor any other check of the account
// (personCheckWays.back is read nowhere else).
//
// It goes the way a new address's code does (account_email_challenges.go),
// kept in the same place as the one code an account waits for: it lasts ten
// minutes, one sent later ends it, five wrong ones spend it — each counted
// with the account's other wrong proofs (person_check_count.go) —, and how
// many are sent in an hour is bounded with an address's own. It is good once,
// for the action it was sent for, from the sign-in that asked.
//
// The code itself is kept nowhere but in the mail: its hash is here, and no
// answer, address, log or audit line has it. The screen, which anyone may be
// sitting at, is told the address by its first letter and its domain.

// errReauthMailGone is a mailed code that ran out, was used, was tried too
// often, or gave way to one sent later.
var errReauthMailGone = errors.New(errorCodeReauthMailExpired)

// reauthMailKept is what the place a new address keeps its settings' revision
// in holds for a code that confirms a person: what it was sent for.
func reauthMailKept(purpose string) string { return "confirm:" + hashAuthMFAValue(purpose) }

// sendReauthMail mails the person a code that confirms it's them for one of
// the two actions that take one.
func sendReauthMail(event *core.RequestEvent) error {
	input := accountReauthMailInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check what was sent to mail a code.", bodyRefusalReason("mailed code", err)))
	}
	user, key, ok, err := reauthFor(event, input.Action)
	if !ok {
		return err
	}
	if input.Action != passwordSetAction && input.Action != passkeyAddAction {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput,
			"A mailed code confirms only "+passwordSetAction+" or "+passkeyAddAction+": send one as action.")
	}
	ways, err := personCheckWaysOf(event.App, user)
	if err != nil {
		return reauthError(event, err)
	}
	back, err := wayBackOf(event.App, user, ways, key.sessionID)
	if err != nil {
		return reauthError(event, err)
	}
	if back.mail == "" || ways.passkey && input.Action == passkeyAddAction {
		return reauthError(event, errPersonCheckMissing)
	}
	settings, err := loadAdministratorSettings(event.App)
	if err != nil {
		return reauthError(event, err)
	}
	claim, err := keepReauthMail(event.App, user.Id, back.mail, reauthPurpose(key), time.Now())
	if err != nil {
		return reauthError(event, err)
	}
	claim.Confirms = input.Action
	// dropped read: the mail's words only; unread, they take the default language.
	language, _ := serverTextLanguage(event.App, user.Id, event.Request)
	if err := deliverAccountEmailChallenge(event, settings, claim, language); err != nil {
		return authEmailDeliveryAPIError(event, "Couldn't send the mail with the code.", err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, accountReauthMailSent{Ticket: claim.Nonce, Mail: maskedAddress(claim.Email),
		ExpiresAt: time.UnixMilli(claim.ExpiresAt).UTC().Format(time.RFC3339Nano)})
}

// keepReauthMail keeps a new code to be mailed, in place of any the account
// waited for.
func keepReauthMail(app core.App, userID, email, purpose string, now time.Time) (accountEmailChallenge, error) {
	if err := admitAccountEmailCodes(app, userID, now); err != nil {
		return accountEmailChallenge{}, err
	}
	nonce, err := generateMFATicket()
	if err != nil {
		return accountEmailChallenge{}, err
	}
	code, err := newAccountEmailCode()
	if err != nil {
		return accountEmailChallenge{}, err
	}
	// Never sent again as it is, so its code isn't kept (code_cipher).
	claim := newAccountEmailChallenge(userID, email, nonce, reauthMailKept(purpose), now)
	claim.Code, claim.CodeHash = code, accountEmailCodeHash(userID, email, nonce, code)
	return claim, keepAccountEmailChallenge(app, claim)
}

// takeMailedCode checks a mailed code a person typed for purpose, and lets it
// go where it is right.
func takeMailedCode(app core.App, userID string, given personCheckGiven, purpose string) error {
	var refused error
	err := app.RunInTransaction(func(txApp core.App) error {
		stored, err := loadAccountEmailChallenge(txApp, userID)
		if err != nil {
			refused = errReauthMailGone
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if subtle.ConstantTimeCompare([]byte(stored.Nonce), []byte(given.MailTicket)) != 1 || stored.BaseRevision != reauthMailKept(purpose) ||
			stored.Status == authMessageConsumed || stored.Status == authMessageFailed || stored.ExpiresAt <= now || stored.Attempts <= 0 {
			refused = errReauthMailGone
			return nil
		}
		spent := `[[status]] = 'consumed'`
		if subtle.ConstantTimeCompare([]byte(stored.CodeHash), []byte(accountEmailCodeHash(userID, stored.Email, stored.Nonce, given.MailCode))) != 1 {
			// Committed: a wrong one is one of its five.
			refused, spent = errPersonCheckRefused, `[[attempts_remaining]] = [[attempts_remaining]] - 1`
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_account_email_challenges}} SET ` + spent + `, [[updated_at]] = {:now}
			WHERE [[user_id]] = {:user} AND [[nonce]] = {:nonce}`).
			Bind(dbx.Params{"now": now, "user": userID, "nonce": stored.Nonce}).Execute()
		return err
	})
	if err != nil {
		return err
	}
	if refused == nil {
		refundAccountEmailCodes(app, userID)
	}
	return refused
}

// reauthMailRefused answers a mailed code that confirms no one any more, or
// one not sent for how many were; false for any other error.
func reauthMailRefused(event *core.RequestEvent, err error) (bool, error) {
	if errors.Is(err, errReauthMailGone) {
		return true, apiError(event, http.StatusConflict, errorCodeReauthMailExpired,
			"This code ran out, was used or tried too often, or a later one was sent: have a new one mailed.")
	}
	var wait accountEmailCodesWait
	if errors.As(err, &wait) {
		event.Response.Header().Set("Retry-After", strconv.Itoa(requestWindowRetryAfter(time.Duration(wait))))
		return true, apiError(event, http.StatusTooManyRequests, errorCodeAccountEmailCodesLimited, wait.Error())
	}
	return false, nil
}
