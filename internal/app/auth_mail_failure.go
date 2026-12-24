package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whoever asks for a mail at the login screen isn't told that it couldn't be
// sent (auth_mail_asked.go), so the administrators are, in their mail
// settings: when the last one failed, what it was for and at which step, by
// the codes a test mail's failure gives (smtpFailureCode). Not to whom, nor
// what the mail server answered, which may name either.
//
// A failure stands beside its mail (failure_code) until the mail server takes
// one again, a test among them; a recipient's refusal, which another mail
// going says nothing of, until that account's next mail goes.

// authMailFailureShown is how long a failure is told at most.
const authMailFailureShown = 30 * 24 * time.Hour

// tellAuthMailFailure notes why a mail recorded as not gone, or not known to
// have gone, wasn't: code is one of Leafen's own.
func tellAuthMailFailure(app core.App, claim authMessageDeliveryClaim, code string) error {
	_, err := app.DB().NewQuery(`UPDATE {{` + authMessagesTable + `}} SET [[failure_code]] = {:code}
		WHERE [[id]] = {:id} AND [[status]] IN ('failed', 'uncertain')`).
		Bind(dbx.Params{"code": code, "id": claim.ID}).Execute()
	return err
}

// lastAuthMailFailure is the last mail asked for at the login screen, or by
// a sign-up, that didn't go or isn't known to have gone; nil for none.
func lastAuthMailFailure(app core.App, now time.Time) (*administratorAuthMailFailure, error) {
	last := struct {
		Kind      string `db:"kind"`
		Code      string `db:"failure_code"`
		UpdatedAt int64  `db:"updated_at"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[kind]], [[failure_code]], [[updated_at]] FROM {{`+authMessagesTable+`}}
		WHERE [[failure_code]] <> '' AND [[updated_at]] > {:since}
		ORDER BY [[updated_at]] DESC LIMIT 1
	`).Bind(dbx.Params{"since": now.Add(-authMailFailureShown).UnixMilli()}), &last)
	if err != nil || !found {
		return nil, err
	}
	return &administratorAuthMailFailure{
		Kind: last.Kind, Code: last.Code, At: time.UnixMilli(last.UpdatedAt).UTC().Format(time.RFC3339Nano),
	}, nil
}

// endAuthMailFailures ends the failures that were the mail server's, once it
// took a mail.
func endAuthMailFailures(app core.App) error {
	_, err := app.DB().NewQuery(`UPDATE {{` + authMessagesTable + `}} SET [[failure_code]] = ''
		WHERE [[failure_code]] <> '' AND [[failure_code]] <> {:recipient}`).
		Bind(dbx.Params{"recipient": errorCodeEmailRecipientRefused}).Execute()
	return err
}
