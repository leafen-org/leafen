package delivery

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A queued mail goes once, however the server ends: stopped, or gone at once.
// Right before a mail's end is sent — the moment the mail server may have it
// from — its row says so (MailEnding), and what the mail server answers is
// written though the server is stopping. A row found saying so when none is on
// its way any more is one whose fate no one knows: it is settled as such
// (MailUncertain) and never sent again, while one that stopped short of its
// end goes again. Every queue that mails keeps to it: the outboxes here, the
// mail that stands behind (mail_behind.go), and what the documents and the
// organization module send from rows of their own (SendQueuedMail).

const (
	// MailEnding marks a row whose mail's end is being sent, in its error
	// code.
	MailEnding = "ending"
	// MailUncertain is what a mail is settled with whose fate is unknown.
	MailUncertain = "delivery_uncertain"
)

// markEnding says in the rows of a lease that the end of the mail they became
// is about to be sent.
func (outbox *MailOutbox) markEnding(ctx context.Context, lease string) error {
	result, err := outbox.queue.Store.DB().NewQuery(`
		UPDATE ` + outbox.table() + ` SET [[error_code]] = {:ending}
		WHERE [[status]] = 'claimed' AND [[lease_token]] = {:lease}
	`).WithContext(ctx).Bind(dbx.Params{"ending": MailEnding, "lease": lease}).Execute()
	if err != nil {
		return err
	}
	if marked, err := result.RowsAffected(); err != nil {
		return err
	} else if marked == 0 {
		return errMailMoved
	}
	return nil
}

// release puts back the rows of a mail that stopped short, as they were.
func (outbox *MailOutbox) release(ctx context.Context, lease string) error {
	_, err := outbox.queue.Store.DB().NewQuery(`
		UPDATE ` + outbox.table() + `
		SET [[status]] = 'pending', [[lease_token]] = '', [[lease_until]] = 0,
			[[error_code]] = CASE [[error_code]] WHEN {:ending} THEN '' ELSE [[error_code]] END
		WHERE [[status]] = 'claimed' AND [[lease_token]] = {:lease}
	`).WithContext(ctx).Bind(dbx.Params{"ending": MailEnding, "lease": lease}).Execute()
	return err
}
