package delivery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The limits every mail outbox keeps.
const (
	// MailLease is how long a turn holds a person's due mail while it sends
	// it; a claim that lapses — the server stopped mid-send — returns it to
	// the queue, or, where the mail server may have the mail, settles it
	// (mail_ending.go).
	MailLease = 2 * time.Minute
	// MailBatch is the most items one mail carries: more due go in the next.
	MailBatch = 20
	// MailGather is how soon after a person's first due item their others
	// falling due still go in its mail: items queued together — a comment
	// mentioning someone many times, several in a few seconds — fall due
	// milliseconds apart and would each wake a turn of their own.
	MailGather = time.Minute
	// MailAttempts are the tries an item gets while its mail is refused.
	MailAttempts = 5
	// MailRetention is how long a settled item is remembered.
	MailRetention = 30 * 24 * time.Hour
	// CleanupLimit is how many settled items a turn forgets at most.
	CleanupLimit = 100
	// mailRecipientsPerTurn is how many people's mail a turn sends.
	mailRecipientsPerTurn = 4
)

// MailQueue is a service's queue of mail to people, in a table of the shape
// MailOutboxTable makes, in its own store.
type MailQueue struct {
	Store Store
	Table string
	// Data is the service whose file Store is, as the backups name it, "" for
	// the documents' (Config.Restored).
	Data string
	// Operation names its sending in what the server records.
	Operation string
	// Letter is what the service makes of a person's due items as they go;
	// userID is "" for a mail to an address, its one item naming it
	// (Queued.Address).
	Letter func(ctx context.Context, userID string, due []Queued, now time.Time) (Letter, error)
	// Also is more mail each turn sends — the documents' mail to addresses
	// rather than people, invitations and notices, which keep queues of their
	// own — and when the next of it falls due (-1 for none); nil for none.
	Also func(ctx context.Context, now time.Time) (int64, error)
	// Behind has its mail stand behind the server's own that can't wait, each
	// item a mail of its own (mail_behind.go); nil for a service's notices.
	Behind *MailBehind
	// Placeless says its table keeps an item of no place (Queued.Place "")
	// without one, its places being rows of the same file.
	Placeless bool
}

// Letter is what a service makes of a person's due mail as it goes.
type Letter struct {
	// Skip are the items that no longer go — seen meanwhile, no longer the
	// person's to see, or mail the person turned off — by ID, each with the
	// reason it is settled skipped with.
	Skip map[string]string
	// Write is the one mail the rest become; it is asked only when some go
	// and a mail server is set.
	Write func(ctx context.Context) (Mail, error)
	// Address is where a mail from behind that names no person goes.
	Address string
	// Still says whether a mail from behind may go yet, asked as its end is
	// about to be sent: what let it may have been taken back on its way. One
	// that may not stops short, and is asked for anew. nil: it may.
	Still func(ctx context.Context) bool
	// Unread is why a mail from behind couldn't be put together just now — a
	// file of it not to be read —: it waits and is tried again as one the mail
	// server refused, and holds up none of the others.
	Unread error
}

// MailOutbox sends a service's mail: each person's due items as one mail.
type MailOutbox struct {
	server *Server
	queue  MailQueue
	// settleHold is how long the write of what a mail server answered holds
	// on: the time a claim keeps the mail.
	settleHold time.Duration
	// line is how mail from behind stands now, held with turnMu.
	line mailLine

	// turnMu keeps one turn at a time; wakeMu guards wake, which a turn
	// under way never holds up.
	turnMu sync.Mutex
	wakeMu sync.Mutex
	wake   func()
}

// MailOutbox is a service's mail outbox; Run keeps it sending.
func (server *Server) MailOutbox(queue MailQueue) *MailOutbox {
	checkTable(queue.Table)
	return &MailOutbox{server: server, queue: queue, settleHold: MailLease - server.config.Log.BusyWait, wake: func() {}}
}

func (outbox *MailOutbox) operation() string { return outbox.queue.Operation }
func (outbox *MailOutbox) turnStage() string { return "mail-turn" }

func (outbox *MailOutbox) setWake(wake func()) {
	outbox.wakeMu.Lock()
	defer outbox.wakeMu.Unlock()
	outbox.wake = wake
}

// Wake has the outbox's runner take a turn now: after the transaction that
// queued mail commits.
func (outbox *MailOutbox) Wake() {
	outbox.wakeMu.Lock()
	wake := outbox.wake
	outbox.wakeMu.Unlock()
	wake()
}

func (outbox *MailOutbox) table() string { return "{{" + outbox.queue.Table + "}}" }

func (outbox *MailOutbox) index(name string) string {
	return "[[idx_" + outbox.queue.Table + "_" + name + "]]"
}

// Queue queues items for their people, each from its Due on, in the store
// given — the caller's transaction, which wakes the outbox once it commits —
// or, nil, the outbox's own. An item queued already stays as it was.
func (outbox *MailOutbox) Queue(ctx context.Context, in Store, now int64, items ...Queued) error {
	store := in
	if store == nil {
		store = outbox.queue.Store
	}
	rows := make([]queuedRow, 0, len(items))
	for _, item := range items {
		recipient, err := mailRecipientKey(item)
		if err != nil {
			return err
		}
		rows = append(rows, queuedRow{ID: item.ID, Place: item.Place, UserID: recipient, Due: item.Due})
	}
	if err := insertQueued(ctx, store, outbox.table(), now, rows, true, outbox.queue.Placeless); err != nil {
		return err
	}
	if in == nil && len(items) > 0 {
		outbox.Wake()
	}
	return nil
}

// SkipPending drops every item still waiting for a person, with its reason:
// mail they turned off.
func (outbox *MailOutbox) SkipPending(in Store, userID, reason string, now time.Time) error {
	if in == nil {
		in = outbox.queue.Store
	}
	_, err := in.DB().NewQuery(`
		UPDATE ` + outbox.table() + `
		SET [[status]] = 'skipped', [[error_code]] = {:reason}, [[lease_token]] = '',
			[[lease_until]] = 0, [[settled_at]] = {:now}, [[updated_at]] = MAX([[created_at]], {:now})
		WHERE [[user_id]] = {:userId} AND [[status]] = 'pending'
	`).Bind(dbx.Params{"userId": userID, "reason": reason, "now": now.UnixMilli()}).Execute()
	return err
}

// Turn sends the mail due, a few people's at a time, each person's due items
// together, and forgets settled items after a month.
func (outbox *MailOutbox) Turn(ctx context.Context, now time.Time) (Turn, error) {
	outbox.turnMu.Lock()
	defer outbox.turnMu.Unlock()
	if err := letGoOfTries(ctx, outbox.queue.Store, outbox.queue.Table, true); err != nil {
		return Turn{Next: -1}, err
	}
	if err := outbox.server.letGoOfRestored(ctx, outbox.queue.Store, outbox.queue.Table, outbox.queue.Data, true, outbox.queue.Behind, now); err != nil {
		return Turn{Next: -1}, err
	}
	if outbox.queue.Behind != nil {
		turn, err := outbox.turnBehind(ctx, now)
		if also := outbox.line.also; also >= 0 && (turn.Next < 0 || also < turn.Next) {
			turn.Next = also
		}
		return turn, err
	}
	turn := Turn{Next: -1}
	if err := outbox.releaseLapsedClaims(ctx, now); err != nil {
		return turn, err
	}
	if err := outbox.prune(ctx, now.Add(-MailRetention)); err != nil {
		return turn, err
	}
	recipients, err := outbox.dueRecipients(ctx, now, mailRecipientsPerTurn+1)
	if err != nil {
		return turn, err
	}
	turn.More = len(recipients) > mailRecipientsPerTurn
	if turn.More {
		recipients = recipients[:mailRecipientsPerTurn]
	}
	turnErrors := []error{}
	for _, userID := range recipients {
		if err := ctx.Err(); err != nil {
			return turn, errors.Join(append(turnErrors, err)...)
		}
		lease, rows, err := outbox.claim(ctx, userID, now)
		if err != nil {
			turnErrors = append(turnErrors, err)
			continue
		}
		if err := outbox.send(ctx, lease, rows, now); err != nil {
			turnErrors = append(turnErrors, err)
		}
	}
	alsoNext := int64(-1)
	if outbox.queue.Also != nil {
		alsoNext, err = outbox.queue.Also(ctx, now)
		if err != nil {
			turnErrors = append(turnErrors, err)
		}
	}
	if turn.Next, err = outbox.nextDue(ctx); err != nil {
		turnErrors = append(turnErrors, err)
	}
	lapse, err := outbox.nextLapse(ctx)
	if err != nil {
		turnErrors = append(turnErrors, err)
	}
	for _, next := range []int64{alsoNext, lapse} {
		if next >= 0 && (turn.Next < 0 || next < turn.Next) {
			turn.Next = next
		}
	}
	return turn, errors.Join(turnErrors...)
}

// releaseLapsedClaims returns the mail of claims that lapsed to the queue, but
// one whose end may have been sent, which is settled as of a fate unknown.
func (outbox *MailOutbox) releaseLapsedClaims(ctx context.Context, now time.Time) error {
	_, err := outbox.queue.Store.DB().NewQuery(`
		UPDATE ` + outbox.table() + `
		SET [[status]] = CASE [[error_code]] WHEN {:ending} THEN 'failed' ELSE 'pending' END,
			[[attempts]] = [[attempts]] + ([[error_code]] = {:ending}),
			[[settled_at]] = CASE [[error_code]] WHEN {:ending} THEN {:now} ELSE 0 END,
			[[error_code]] = CASE [[error_code]] WHEN {:ending} THEN {:uncertain} ELSE [[error_code]] END,
			[[lease_token]] = '', [[lease_until]] = 0, [[updated_at]] = MAX([[created_at]], {:now})
		WHERE [[rowid]] IN (
			SELECT [[rowid]] FROM ` + outbox.table() + `
			INDEXED BY ` + outbox.index("claimed") + `
			WHERE [[status]] = 'claimed' AND [[lease_until]] <= {:now}
			ORDER BY [[lease_until]], [[notification_id]] LIMIT {:limit}
		)
	`).WithContext(ctx).Bind(dbx.Params{
		"now": now.UnixMilli(), "limit": CleanupLimit, "ending": MailEnding, "uncertain": MailUncertain,
	}).Execute()
	return err
}

func (outbox *MailOutbox) prune(ctx context.Context, before time.Time) error {
	_, err := outbox.queue.Store.DB().NewQuery(`
		DELETE FROM ` + outbox.table() + `
		WHERE [[rowid]] IN (
			SELECT [[rowid]] FROM ` + outbox.table() + `
			INDEXED BY ` + outbox.index("settled") + `
			WHERE [[settled_at]] > 0 AND [[settled_at]] < {:before}
			ORDER BY [[settled_at]], [[notification_id]] LIMIT {:limit}
		)
	`).WithContext(ctx).Bind(dbx.Params{
		"before": before.UnixMilli(), "limit": CleanupLimit,
	}).Execute()
	return err
}

// dueRecipients are the people whose mail is due, earliest first.
func (outbox *MailOutbox) dueRecipients(ctx context.Context, now time.Time, limit int) ([]string, error) {
	userIDs := []string{}
	err := outbox.queue.Store.DB().NewQuery(`
		SELECT [[user_id]] FROM ` + outbox.table() + `
		INDEXED BY ` + outbox.index("due") + `
		WHERE [[status]] = 'pending' AND [[next_attempt_at]] <= {:now}
		GROUP BY [[user_id]] ORDER BY MIN([[next_attempt_at]]), [[user_id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "limit": limit}).Column(&userIDs)
	return userIDs, err
}

func (outbox *MailOutbox) nextDue(ctx context.Context) (int64, error) {
	var due int64 = -1
	err := outbox.queue.Store.DB().NewQuery(`
		SELECT COALESCE(MIN([[next_attempt_at]]), -1) FROM ` + outbox.table() + `
		INDEXED BY ` + outbox.index("due") + `
		WHERE [[status]] = 'pending'
	`).WithContext(ctx).Row(&due)
	return due, err
}

// nextLapse is when the first claim ends, -1 for none: a turn the store
// stopped while mail was claimed — another program holding the write lock —
// leaves it claimed, and the runner comes back as the claim lapses to send
// it, where with nothing else due it waited its hour.
func (outbox *MailOutbox) nextLapse(ctx context.Context) (int64, error) {
	var lapse int64 = -1
	err := outbox.queue.Store.DB().NewQuery(`
		SELECT COALESCE(MIN([[lease_until]]), -1) FROM ` + outbox.table() + `
		INDEXED BY ` + outbox.index("claimed") + `
		WHERE [[status]] = 'claimed'
	`).WithContext(ctx).Row(&lapse)
	return lapse, err
}

type storedMail struct {
	NotificationID string `db:"notification_id"`
	WorkspaceID    string `db:"workspace_id"`
	UserID         string `db:"user_id"`
	Attempts       int    `db:"attempts"`
}

// claim leases one person's due mail so a single send takes it — with
// what of theirs falls due within MailGather, so items queued together go
// together, an address's one at a time; a lease that lapses returns it to
// the queue.
func (outbox *MailOutbox) claim(ctx context.Context, userID string, now time.Time) (string, []storedMail, error) {
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", nil, err
	}
	lease := hex.EncodeToString(tokenBytes)
	rows := []storedMail{}
	gather, limit := now.Add(MailGather), MailBatch
	if isMailAddress(userID) {
		gather, limit = now, 1
	}
	err := outbox.queue.Store.RunInTransaction(func(store Store) error {
		if err := store.DB().NewQuery(`
			SELECT [[notification_id]], COALESCE([[workspace_id]], '') AS [[workspace_id]], [[user_id]], [[attempts]]
			FROM ` + outbox.table() + `
			INDEXED BY ` + outbox.index("due") + `
			WHERE [[status]] = 'pending' AND [[next_attempt_at]] <= {:gather} AND [[user_id]] = {:userId}
			ORDER BY [[next_attempt_at]], [[notification_id]] LIMIT {:limit}
		`).WithContext(ctx).Bind(dbx.Params{
			"gather": gather.UnixMilli(), "userId": userID, "limit": limit,
		}).All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			if _, err := store.DB().NewQuery(`
				UPDATE ` + outbox.table() + `
				SET [[status]] = 'claimed', [[lease_token]] = {:lease}, [[lease_until]] = {:until},
					[[updated_at]] = MAX([[created_at]], {:now})
				WHERE [[notification_id]] = {:id} AND [[status]] = 'pending'
			`).WithContext(ctx).Bind(dbx.Params{
				"id": row.NotificationID, "lease": lease,
				"until": now.Add(MailLease).UnixMilli(), "now": now.UnixMilli(),
			}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	return lease, rows, err
}

// settle ends the claimed items of one lease as sent, skipped or failed, or
// ("retry") returns them for a later try, failed once they had their tries.
func (outbox *MailOutbox) settle(
	ctx context.Context, lease string, rows []storedMail, status, code string, now time.Time,
) error {
	return outbox.queue.Store.RunInTransaction(func(store Store) error {
		for _, row := range rows {
			attempts := row.Attempts
			settledAt := now.UnixMilli()
			nextStatus := status
			nextAttemptAt := int64(0)
			if status == "retry" {
				attempts++
				nextStatus = "pending"
				settledAt = 0
				nextAttemptAt = now.Add(mailRetryDelay(attempts)).UnixMilli()
				if attempts >= MailAttempts {
					nextStatus = "failed"
					settledAt = now.UnixMilli()
					nextAttemptAt = 0
				}
			} else if status == "sent" || status == "failed" {
				attempts++
			}
			if _, err := store.DB().NewQuery(`
				UPDATE ` + outbox.table() + `
				SET [[status]] = {:status}, [[attempts]] = {:attempts},
					[[next_attempt_at]] = CASE WHEN {:status} = 'pending'
						THEN MAX([[due_at]], {:nextAttemptAt}) ELSE [[next_attempt_at]] END,
					[[lease_token]] = '', [[lease_until]] = 0, [[error_code]] = {:errorCode},
					[[settled_at]] = {:settledAt}, [[updated_at]] = MAX([[created_at]], {:now})
				WHERE [[notification_id]] = {:id} AND [[status]] = 'claimed' AND [[lease_token]] = {:lease}
			`).WithContext(ctx).Bind(dbx.Params{
				"id": row.NotificationID, "lease": lease, "status": nextStatus, "attempts": attempts,
				"nextAttemptAt": nextAttemptAt, "errorCode": code, "settledAt": settledAt,
				"now": now.UnixMilli(),
			}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
}

// settleAfterSend settles items a mail server has taken, or may have, while
// their claim keeps them: the write holds on through a busy store
// (HoldAfterSend), and is made though the server is stopping.
func (outbox *MailOutbox) settleAfterSend(
	ctx context.Context, lease string, rows []storedMail, status, code string, now time.Time,
) error {
	return outbox.server.holdAfterSend(ctx, outbox.queue.Operation, now.Add(outbox.settleHold), func() error {
		return outbox.settle(context.WithoutCancel(ctx), lease, rows, status, code, now)
	})
}

// mailRetryDelay is how long a refused mail waits before its next try.
func mailRetryDelay(attempt int) time.Duration {
	switch {
	case attempt <= 1:
		return time.Minute
	case attempt == 2:
		return 5 * time.Minute
	case attempt == 3:
		return 15 * time.Minute
	default:
		return time.Hour
	}
}

// send sends one person's claimed items as one mail. A person without an
// address, or whose account may not act, gets none; the service drops what
// no longer goes (Letter). Only a mail never sent is tried again, so a send
// whose fate is unknown never repeats, the server gone as it went included
// (mail_ending.go).
func (outbox *MailOutbox) send(ctx context.Context, lease string, rows []storedMail, now time.Time) error {
	if len(rows) == 0 {
		return nil
	}
	server := outbox.server
	recipient, unreachable, err := outbox.recipientOf(ctx, rows[0].UserID)
	if err != nil {
		return err
	}
	if unreachable != "" {
		return outbox.settle(ctx, lease, rows, "skipped", unreachable, now)
	}
	due := make([]Queued, len(rows))
	for index, row := range rows {
		due[index] = queuedOf(row)
	}
	letter, err := outbox.queue.Letter(ctx, due[0].UserID, due, now)
	if err != nil {
		return err
	}
	sending := []storedMail{}
	skipped := map[string][]storedMail{}
	reasons := []string{}
	for _, row := range rows {
		reason, skip := letter.Skip[row.NotificationID]
		if !skip {
			sending = append(sending, row)
			continue
		}
		if _, known := skipped[reason]; !known {
			reasons = append(reasons, reason)
		}
		skipped[reason] = append(skipped[reason], row)
	}
	for _, reason := range reasons {
		if err := outbox.settle(ctx, lease, skipped[reason], "skipped", reason, now); err != nil {
			return err
		}
	}
	if len(sending) == 0 {
		return nil
	}
	mailServer, err := server.config.MailServer(ctx)
	switch {
	case errors.Is(err, ErrNoMailServer):
		return outbox.settle(ctx, lease, sending, "skipped", "email_unavailable", now)
	case errors.Is(err, ErrMailServerUnreadable):
		return outbox.settle(ctx, lease, sending, "retry", "smtp_settings_unreadable", now)
	case err != nil:
		return err
	}
	mail, err := letter.Write(ctx)
	if err != nil {
		return err
	}
	if due[0].Address != "" {
		settled := AddressMailSettled{}
		if mail, settled, err = outbox.inviteByMail(ctx, sending[0], mail, now); err != nil {
			return err
		} else if settled.Held != "" {
			return outbox.holdBack(ctx, lease, sending[0], settled, now)
		}
	}
	outcome, sendErr := deliverQueued(ctx, mailServer, recipient, mail, func() error { return outbox.markEnding(ctx, lease) })
	switch outcome {
	case Accepted:
		return outbox.settleAfterSend(ctx, lease, sending, "sent", "", now)
	case Uncertain:
		server.config.Log.Failed(outbox.queue.Operation, "delivery-uncertain", sendErr)
		return outbox.settleAfterSend(ctx, lease, sending, "failed", MailUncertain, now)
	case Stopped:
		return errors.Join(sendErr, outbox.release(context.WithoutCancel(ctx), lease))
	default:
		server.config.Log.Failed(outbox.queue.Operation, "delivery-failed", sendErr)
		return outbox.settle(context.WithoutCancel(ctx), lease, sending, "retry", "delivery_failed", now)
	}
}
