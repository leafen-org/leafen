package app

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var (
	errAuthMessageInvalid  = errors.New(errorCodeAuthTokenInvalid)
	errAuthMessageConsumed = errors.New(errorCodeAuthTokenConsumed)
)

const authMessageSendingUncertainAfter = 2*authSMTPTimeout + time.Second

// Each mail sent with a link is a row of its own, and its link lives for as
// long as its kind's do (authMessageLifetime): a second mail leaves the first
// one's link open, so whichever of them its person opens works, and using one
// ends the others. An address gets authMailLiveLinks of a kind whose links are
// still open at most, each authMailIntervalSeconds after the one before,
// whoever asks. Asked for past that, no mail goes and no link is pushed out:
// those its mailbox has still open it. What the mail server surely didn't
// take counts for nothing, as it brought no one a link.

type storedAuthMessage struct {
	ID        string `db:"id"`
	UserID    string `db:"user_id"`
	Recipient string `db:"recipient"`
	Status    string `db:"status"`
	ExpiresAt int64  `db:"expires_at"`
}

type authMessageDeliveryClaim struct {
	Token               string
	ID                  string
	Dispatch            bool
	ReconciledUncertain bool
}

// claimAuthMessageDelivery is the sole owner of whether an address gets a mail
// asked for at a moment, and commits it as sending before the mail server is
// asked: one a stop of the server cut short is never sent again by itself, as
// it may have gone.
func claimAuthMessageDelivery(app core.App, userID, kind, recipient string, asked time.Time) (authMessageDeliveryClaim, error) {
	claim := authMessageDeliveryClaim{}
	err := app.RunInTransaction(func(txApp core.App) error {
		now := time.Now().UTC()
		current, err := findAccountByEmail(txApp, recipient)
		if err != nil || current.Id != userID || (kind == authMessageVerification && normalizePageShareEmail(current.Email()) != recipient) {
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			return refusedUnlessStorage(errAuthMessageInvalid, err)
		}
		if claim.ReconciledUncertain, err = settleCutAuthMessages(txApp, userID, kind, now); err != nil {
			return err
		}
		if due, err := authMessageDue(txApp, userID, kind, recipient, asked, now); err != nil || !due {
			return err
		}
		if err := dropEndedAuthMessages(txApp, userID, kind, now); err != nil {
			return err
		}
		token, hash, err := newAuthMessageToken()
		if err != nil {
			return err
		}
		claim.Token, claim.ID, claim.Dispatch = token, "ham3_"+hash[:20], true
		_, err = txApp.DB().Insert(authMessagesTable, dbx.Params{
			"id": claim.ID, "user_id": userID, "kind": kind, "recipient": recipient, "token_hash": hash, "format_version": 3,
			"status": authMessageSending, "expires_at": now.Add(authMessageLifetime(kind)).UnixMilli(),
			"consumed_at": 0, "created_at": asked.UnixMilli(), "updated_at": now.UnixMilli(),
		}).Execute()
		return err
	})
	return claim, err
}

// authMessageDue says whether a mail asked for goes to the address. A mail's
// created_at is when it was asked for, so one asked for a whole interval after
// another is due however long the first waited to be sent, and one a stop of
// the server left is found sent already when it is asked for again
// (product_afterwork_kept.go). A mail of a later moment than now, from before
// the server's clock was set back, holds up none.
func authMessageDue(app core.App, userID, kind, recipient string, asked, now time.Time) (bool, error) {
	sent := struct {
		Open int   `db:"open"`
		Last int64 `db:"last"`
	}{}
	err := app.DB().NewQuery(`
		SELECT COALESCE(SUM([[status]] <> {:consumed} AND [[expires_at]] > {:now}), 0) AS [[open]],
			COALESCE(MAX(CASE WHEN [[created_at]] <= {:now} THEN [[created_at]] END), 0) AS [[last]]
		FROM {{` + authMessagesTable + `}}
		WHERE [[user_id]] = {:userId} AND [[kind]] = {:kind} AND [[recipient]] = {:recipient} AND [[status]] <> {:failed}
	`).Bind(dbx.Params{
		"consumed": authMessageConsumed, "failed": authMessageFailed, "now": now.UnixMilli(),
		"userId": userID, "kind": kind, "recipient": recipient,
	}).One(&sent)
	return sent.Open < authMailLiveLinks && asked.UnixMilli()-sent.Last >= authMailIntervalSeconds*1000, err
}

// settleCutAuthMessages records an account's mails a stop of the server cut
// short as not known to have gone, and says whether there were any.
func settleCutAuthMessages(app core.App, userID, kind string, now time.Time) (bool, error) {
	result, err := app.DB().NewQuery(`
		UPDATE {{` + authMessagesTable + `}}
		SET [[status]] = {:uncertain}, [[failure_code]] = {:reason}, [[updated_at]] = {:now}
		WHERE [[user_id]] = {:userId} AND [[kind]] = {:kind} AND [[status]] = {:sending} AND [[updated_at]] <= {:cut}
	`).Bind(dbx.Params{
		"uncertain": authMessageUncertain, "reason": errorCodeEmailDeliveryUncertain, "now": now.UnixMilli(),
		"userId": userID, "kind": kind, "sending": authMessageSending, "cut": now.Add(-authMessageSendingUncertainAfter).UnixMilli(),
	}).Execute()
	if err != nil {
		return false, err
	}
	settled, err := result.RowsAffected()
	return settled > 0, err
}

// dropEndedAuthMessages lets go of every mail whose link has ended, whoever's
// it was, but one whose failure the administrators are still told
// (auth_mail_failure.go); and of this account's that failed, as the one about
// to go says anew whether its mail goes.
func dropEndedAuthMessages(app core.App, userID, kind string, now time.Time) error {
	for _, ended := range []string{
		`[[expires_at]] <= {:now} AND ([[failure_code]] = '' OR [[updated_at]] <= {:told})`,
		`[[user_id]] = {:userId} AND [[kind]] = {:kind} AND ([[status]] = {:failed} OR [[expires_at]] <= {:now})`,
	} {
		if _, err := app.DB().NewQuery(`DELETE FROM {{` + authMessagesTable + `}} WHERE ` + ended).Bind(dbx.Params{
			"now": now.UnixMilli(), "told": now.Add(-authMailFailureShown).UnixMilli(),
			"userId": userID, "kind": kind, "failed": authMessageFailed,
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// newAuthMessageToken makes a link's token, which only its mail holds: what is
// kept is its hash.
func newAuthMessageToken() (token, hash string, err error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", "", err
	}
	token = "lat_" + base64.RawURLEncoding.EncodeToString(random)
	return token, hashAuthMessageToken(token), nil
}

// recordAuthMessageDelivery keeps what became of a mail; why one didn't go is
// told apart (tellAuthMailFailure). One its person used, or that ended,
// before the mail server had answered stays so. The link of one that surely
// didn't go ends, as no one has it.
func recordAuthMessageDelivery(app core.App, id string, status string) error {
	switch status {
	case authMessageDelivered, authMessageFailed, authMessageUncertain:
	default:
		return errAuthMessageInvalid
	}
	now := time.Now().UTC().UnixMilli()
	result, err := app.DB().NewQuery(`
		UPDATE {{` + authMessagesTable + `}}
		SET [[status]] = CASE WHEN [[status]] = {:sending} THEN {:status} ELSE [[status]] END,
			[[expires_at]] = CASE WHEN [[status]] = {:sending} AND {:status} = {:failed} THEN {:now} ELSE [[expires_at]] END,
			[[updated_at]] = {:now}
		WHERE [[id]] = {:id}
	`).Bind(dbx.Params{
		"sending": authMessageSending, "status": status, "failed": authMessageFailed, "now": now, "id": id,
	}).Execute()
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed != 1 {
		return refusedUnlessStorage(errAuthMessageInvalid, err)
	}
	return nil
}

// endPasswordResetLinks ends every reset link the account was mailed, as its
// password became another: whoever held one could choose it again.
func endPasswordResetLinks(app core.App, userID string) error {
	return endAuthMessages(app, `[[user_id]] = {:userId} AND [[kind]] = {:reset}`,
		dbx.Params{"userId": userID, "reset": authMessagePasswordReset})
}

// endAuthMessagesOfLeftAddresses ends the links mailed to addresses the
// account has no more.
func endAuthMessagesOfLeftAddresses(app core.App, userID string) error {
	return endAuthMessages(app, `[[user_id]] = {:userId}
		AND [[recipient]] NOT IN (SELECT [[email]] FROM {{leafen_account_emails}} WHERE [[user_id]] = {:userId})`, dbx.Params{"userId": userID})
}

// endAuthMessages ends the links of the mails where picks. When a mail failed
// (updated_at) stays as the administrators are told it.
func endAuthMessages(app core.App, where string, params dbx.Params) error {
	params["consumed"], params["now"] = authMessageConsumed, time.Now().UTC().UnixMilli()
	_, err := app.DB().NewQuery(`UPDATE {{` + authMessagesTable + `}}
		SET [[status]] = {:consumed}, [[consumed_at]] = {:now}
		WHERE [[status]] <> {:consumed} AND ` + where).Bind(params).Execute()
	return err
}

// checkAuthMessage finds the unused, unexpired message a token names, as
// consumeAuthMessage does, without using it.
func checkAuthMessage(app core.App, token string, kind string) error {
	if len(token) < 40 || len(token) > 128 {
		return errAuthMessageInvalid
	}
	message, err := findAuthMessageForConsume(app, hashAuthMessageToken(token), kind)
	if errors.Is(err, sql.ErrNoRows) {
		return errAuthMessageInvalid
	}
	if err != nil {
		return err
	}
	if message.Status == authMessageConsumed {
		return errAuthMessageConsumed
	}
	if message.ExpiresAt <= time.Now().UTC().UnixMilli() {
		return errAuthMessageInvalid
	}
	user, err := app.FindRecordById("users", message.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return errAuthMessageInvalid
	}
	if err != nil {
		return err
	}
	identity, err := findAccountByEmail(app, message.Recipient)
	if err != nil || identity.Id != user.Id {
		return refusedUnlessStorage(errAuthMessageInvalid, err)
	}
	return nil
}

func consumeAuthMessage(
	app core.App,
	token string,
	kind string,
	apply func(core.App, *core.Record) error,
) (*core.Record, error) {
	if len(token) < 40 || len(token) > 128 {
		return nil, errAuthMessageInvalid
	}
	var consumed *core.Record
	tokenHash := hashAuthMessageToken(token)
	err := app.RunInTransaction(func(txApp core.App) error {
		message, err := findAuthMessageForConsume(txApp, tokenHash, kind)
		if errors.Is(err, sql.ErrNoRows) {
			return errAuthMessageInvalid
		}
		if err != nil {
			return err
		}
		if message.Status == authMessageConsumed {
			return errAuthMessageConsumed
		}
		if message.ExpiresAt <= time.Now().UTC().UnixMilli() {
			return errAuthMessageInvalid
		}
		user, err := txApp.FindRecordById("users", message.UserID)
		if err != nil {
			return err
		}
		identity, err := findAccountByEmail(txApp, message.Recipient)
		if err != nil || identity.Id != user.Id || (kind == authMessageVerification && normalizePageShareEmail(user.Email()) != message.Recipient) {
			return refusedUnlessStorage(errAuthMessageInvalid, err)
		}
		// The account's other links of the kind end with this one: they would do
		// what it does.
		if err := endAuthMessages(txApp, `[[user_id]] = {:userId} AND [[kind]] = {:kind}`,
			dbx.Params{"userId": message.UserID, "kind": kind}); err != nil {
			return err
		}
		if err := apply(txApp, user); err != nil {
			return err
		}
		consumed = user
		return nil
	})
	return consumed, err
}

func findAuthMessageForConsume(app core.App, tokenHash string, kind string) (storedAuthMessage, error) {
	message := storedAuthMessage{}
	err := app.DB().NewQuery(`
		SELECT [[id]], [[user_id]], [[recipient]], [[status]], [[expires_at]]
		FROM {{leafen_auth_messages}}
		WHERE [[token_hash]] = {:hash} AND [[kind]] = {:kind}
		LIMIT 1
	`).Bind(dbx.Params{"hash": tokenHash, "kind": kind}).One(&message)
	return message, err
}

func hashAuthMessageToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
