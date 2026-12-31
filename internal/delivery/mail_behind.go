package delivery

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The line behind: mail that waits for the mail that can't (mail_road.go),
// such as what installed apps ask for. It keeps an outbox's table as any mail
// does and goes by rules of its own:
//
//   - One at a time, a little apart (behindApart), the places it belongs to —
//     the apps — taking turns, so one that asked for a hundred holds up no
//     other's.
//   - A mail goes once, however the server ends (mail_ending.go).
//   - While the mail server itself fails, the whole line waits, longer each
//     time, and none of its mails has spent a try; what waited past Late isn't
//     sent any more.
//   - The row names no address: the service gives it as the mail goes
//     (Letter.Address), and lets go of it as the mail is settled (Settled).

// MailBehind is how a queue whose mail stands behind goes about it.
type MailBehind struct {
	// Late is how long after it fell due a mail is given up.
	Late time.Duration
	// Keep is how long a settled mail's row is kept.
	Keep time.Duration
	// Held says the line waits as it stands: none of it sets out, and what is
	// past Late is given up all the same. nil: never.
	Held func(ctx context.Context) bool
	// Settled is told of a mail that went — or may have, which nothing says
	// for sure —, or never will, in the write that settles it, for the service
	// to let go of what it kept of it.
	Settled func(ctx context.Context, in Store, id string, went bool) error
}

const (
	// behindApart is how far apart the line's mails set out: twenty a minute,
	// fewer than the hosted mail services with a limit take in one, so there
	// is room for those that can't wait.
	behindApart = 3 * time.Second
	// behindHeldLook is how soon a line that is held looks again.
	behindHeldLook = 30 * time.Second
	// behindLease outlasts the longest send of a mail with files.
	behindLease = 4 * time.Minute
	// behindBytesASecond is the slowest line a mail's files are waited for.
	behindBytesASecond = 128 << 10
)

// mailLine is how the line stands, between turns.
type mailLine struct {
	// begun says a turn was taken since the server started: what was on its
	// way before is no one's any more.
	begun bool
	// place is whose mail went last.
	place string
	// next is when the line goes on, and troubles how often in a row the mail
	// server failed it.
	next     time.Time
	troubles int
	// also is when the queue's other work of a turn is next due (MailQueue.Also), -1 for none.
	also int64
}

// deliverQueued sends a queued mail that isn't from behind: an invitation
// ahead of those that are, as its person waits for it, and a person's notices
// beside them.
func deliverQueued(ctx context.Context, server MailServer, recipient string, mail Mail, ending func() error) (Outcome, error) {
	message := WriteMail(server.Sender, recipient, mail)
	if mail.Invitation != "" {
		return SendQueuedMail(ctx, server, recipient, message, ending)
	}
	return sendQueued(ctx, server, recipient, message, ending)
}

// behindMail is a mail of the line.
type behindMail struct {
	ID       string `db:"notification_id"`
	Place    string `db:"workspace_id"`
	UserID   string `db:"user_id"`
	Due      int64  `db:"due_at"`
	Attempts int    `db:"attempts"`
	lease    string
}

// turnBehind sends the next mail of the line, where the road is clear.
func (outbox *MailOutbox) turnBehind(ctx context.Context, now time.Time) (Turn, error) {
	turn := Turn{Next: -1}
	if err := outbox.releaseBehind(ctx, now); err != nil {
		return turn, err
	}
	if err := outbox.prune(ctx, now.Add(-outbox.queue.Behind.Keep)); err != nil {
		return turn, err
	}
	outbox.line.also = -1
	if outbox.queue.Also != nil {
		var err error
		if outbox.line.also, err = outbox.queue.Also(ctx, now); err != nil {
			return turn, err
		}
	}
	mail, waits, err := outbox.nextBehind(ctx, now)
	if err != nil {
		return turn, err
	}
	if !waits {
		return turn, outbox.nextTurn(ctx, &turn, now)
	}
	if now.UnixMilli()-mail.Due > outbox.queue.Behind.Late.Milliseconds() {
		turn.More = true
		return turn, outbox.settleBehind(ctx, mail, "skipped", "too_late", now)
	}
	if held := outbox.queue.Behind.Held; held != nil && held(ctx) {
		turn.Next = now.Add(behindHeldLook).UnixMilli()
		return turn, nil
	}
	server, err := outbox.server.config.MailServer(ctx)
	switch {
	case errors.Is(err, ErrNoMailServer):
		turn.More = true
		return turn, outbox.settleBehind(ctx, mail, "skipped", "email_unavailable", now)
	case errors.Is(err, ErrMailServerUnreadable):
		outbox.line.next = now.Add(mailRoadTrouble)
	case err != nil:
		return turn, err
	}
	at := mailRoadTo(server).clearAt(now)
	if outbox.line.next.After(at) {
		at = outbox.line.next
	}
	if at.After(now) {
		turn.Next = at.UnixMilli()
		return turn, nil
	}
	if err := outbox.sendBehind(ctx, server, mail, now); err != nil {
		return turn, err
	}
	return turn, outbox.nextTurn(ctx, &turn, now)
}

// nextTurn is when the line's next turn comes.
func (outbox *MailOutbox) nextTurn(ctx context.Context, turn *Turn, now time.Time) error {
	due, err := outbox.nextDue(ctx)
	if err != nil {
		return err
	}
	if due >= 0 {
		due = max(due, now.UnixMilli(), outbox.line.next.UnixMilli())
	}
	lapse, err := outbox.nextLapse(ctx)
	if err != nil {
		return err
	}
	if turn.Next = due; lapse >= 0 && (due < 0 || lapse < due) {
		turn.Next = lapse
	}
	return nil
}

// nextBehind is the mail whose turn it is, of the places that have one due:
// the place after the last one's, and of it the one due first.
func (outbox *MailOutbox) nextBehind(ctx context.Context, now time.Time) (behindMail, bool, error) {
	mail := behindMail{}
	err := outbox.queue.Store.DB().NewQuery(`
		SELECT [[notification_id]], [[workspace_id]], [[user_id]], [[due_at]], [[attempts]] FROM ` + outbox.table() + `
		INDEXED BY ` + outbox.index("due") + `
		WHERE [[status]] = 'pending' AND [[next_attempt_at]] <= {:now}
		ORDER BY [[workspace_id]] <= {:last}, [[workspace_id]], [[next_attempt_at]], [[created_at]], [[notification_id]] LIMIT 1
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "last": outbox.line.place}).One(&mail)
	if errors.Is(err, sql.ErrNoRows) {
		return mail, false, nil
	}
	return mail, err == nil, err
}

// releaseBehind takes back what was on its way when the server stopped, or
// what a turn couldn't settle in its lease: a mail whose end may have been
// sent is settled, and one that stopped short of it waits again.
func (outbox *MailOutbox) releaseBehind(ctx context.Context, now time.Time) error {
	until := now.UnixMilli()
	if !outbox.line.begun {
		until = now.Add(behindLease).UnixMilli()
	}
	left := []struct {
		behindMail
		Lease string `db:"lease_token"`
		Code  string `db:"error_code"`
	}{}
	if err := outbox.queue.Store.DB().NewQuery(`
		SELECT [[notification_id]], [[workspace_id]], [[user_id]], [[due_at]], [[attempts]], [[lease_token]], [[error_code]]
		FROM ` + outbox.table() + ` INDEXED BY ` + outbox.index("claimed") + `
		WHERE [[status]] = 'claimed' AND [[lease_until]] <= {:until}
	`).WithContext(ctx).Bind(dbx.Params{"until": until}).All(&left); err != nil {
		return err
	}
	for _, each := range left {
		each.lease = each.Lease
		var err error
		if each.Code == MailEnding {
			err = outbox.settleBehind(ctx, each.behindMail, "failed", MailUncertain, now)
		} else {
			err = outbox.waitAgain(ctx, each.behindMail, now)
		}
		if err != nil {
			return err
		}
	}
	outbox.line.begun = true
	return nil
}

// sendBehind sends one mail of the line and keeps what became of it.
func (outbox *MailOutbox) sendBehind(ctx context.Context, server MailServer, mail behindMail, now time.Time) error {
	letter, err := outbox.queue.Letter(ctx, mail.UserID, []Queued{{ID: mail.ID, Place: mail.Place, UserID: mail.UserID, Due: mail.Due, Attempts: mail.Attempts}}, now)
	if err != nil {
		return err
	}
	if letter.Unread != nil {
		outbox.server.config.Log.Failed(outbox.queue.Operation, "mail-unread", letter.Unread)
		return outbox.refusedBehind(ctx, mail, "mail_unread", now)
	}
	recipient, unreachable := letter.Address, ""
	if recipient == "" {
		if recipient, unreachable, err = outbox.recipientOf(ctx, mail.UserID); err != nil {
			return err
		}
	}
	if reason, skip := letter.Skip[mail.ID]; skip {
		unreachable = reason
	}
	if unreachable != "" {
		return outbox.settleBehind(ctx, mail, "skipped", unreachable, now)
	}
	written, err := letter.Write(ctx)
	if err != nil {
		return err
	}
	message := WriteMail(server.Sender, recipient, written)
	road := mailRoadTo(server)
	over, ending, end, clear := road.behind(ctx)
	if !clear {
		return nil
	}
	defer end()
	if mail.lease, err = outbox.claimBehind(ctx, mail, now); errors.Is(err, errMailMoved) {
		return nil
	} else if err != nil {
		return err
	}
	outbox.line.place, outbox.line.next = mail.Place, now.Add(apart())
	size, unmarked := time.Duration(len(message)), error(nil)
	outcome, sendErr := sendMail(over, server, recipient, message, mailPace{
		body: MailTimeout + size*time.Second/behindBytesASecond, answer: MailTimeout + size*time.Second/(1<<20),
		ending: func() error {
			if letter.Still != nil && !letter.Still(ctx) {
				return errGaveWay
			}
			if unmarked = outbox.markEnding(ctx, mail.lease); unmarked == nil && !ending() {
				return errGaveWay
			}
			return unmarked
		},
	})
	// What became of it is kept though the server is stopping.
	ctx, failed := context.WithoutCancel(ctx), outbox.server.config.Log.Failed
	settled := time.Now().UTC()
	switch {
	case outcome == Accepted:
		outbox.line.troubles = 0
		return outbox.settleSent(ctx, mail, "sent", "", settled)
	case outcome == Uncertain:
		failed(outbox.queue.Operation, "delivery-uncertain", sendErr)
		return outbox.settleSent(ctx, mail, "failed", MailUncertain, settled)
	case unmarked != nil:
		return errors.Join(unmarked, outbox.waitAgain(ctx, mail, settled))
	case over.Err() != nil, errors.Is(sendErr, errGaveWay):
		outbox.line.next = settled
		return outbox.waitAgain(ctx, mail, settled)
	case mailServerFailed(sendErr):
		failed(outbox.queue.Operation, "delivery-failed", sendErr)
		outbox.line.troubles++
		outbox.line.next = settled.Add(mailRetryDelay(min(outbox.line.troubles, 3)))
		return outbox.waitAgain(ctx, mail, settled)
	default:
		failed(outbox.queue.Operation, "delivery-failed", sendErr)
		return outbox.refusedBehind(ctx, mail, "delivery_failed", settled)
	}
}

// refusedBehind has a mail that couldn't go wait for its next try, or gives it
// up after its last.
func (outbox *MailOutbox) refusedBehind(ctx context.Context, mail behindMail, code string, now time.Time) error {
	if mail.Attempts++; mail.Attempts >= MailAttempts {
		return outbox.settleBehind(ctx, mail, "failed", code, now)
	}
	return outbox.waitAgain(ctx, mail, now.Add(mailRetryDelay(mail.Attempts)))
}

// settleSent settles a mail the mail server has, or may have, holding on
// through a busy store while its lease keeps it.
func (outbox *MailOutbox) settleSent(ctx context.Context, mail behindMail, status, code string, now time.Time) error {
	return outbox.server.holdAfterSend(ctx, outbox.queue.Operation, now.Add(MailTimeout), func() error {
		return outbox.settleBehind(ctx, mail, status, code, now)
	})
}

// claimBehind takes a mail as it sets out.
func (outbox *MailOutbox) claimBehind(ctx context.Context, mail behindMail, now time.Time) (string, error) {
	lease := rand.Text()
	return lease, outbox.changeBehind(ctx, outbox.queue.Store, mail.ID, "", `[[status]] = 'claimed', [[lease_token]] = {:taken},
		[[lease_until]] = {:until}, [[error_code]] = ''`, dbx.Params{"taken": lease, "until": now.Add(behindLease).UnixMilli()})
}

// waitAgain puts a mail that didn't go back in the line, from at on; one the
// service dropped meanwhile is gone.
func (outbox *MailOutbox) waitAgain(ctx context.Context, mail behindMail, at time.Time) error {
	err := outbox.changeBehind(ctx, outbox.queue.Store, mail.ID, mail.lease, `[[status]] = 'pending', [[lease_token]] = '', [[lease_until]] = 0,
		[[error_code]] = '', [[attempts]] = {:attempts}, [[next_attempt_at]] = MAX([[due_at]], {:at})`,
		dbx.Params{"attempts": mail.Attempts, "at": at.UnixMilli()})
	if errors.Is(err, errMailMoved) {
		return nil
	}
	return err
}

// settleBehind ends a mail, and has the service let go of what it kept of it.
func (outbox *MailOutbox) settleBehind(ctx context.Context, mail behindMail, status, code string, now time.Time) error {
	return outbox.queue.Store.RunInTransaction(func(in Store) error {
		if err := outbox.changeBehind(ctx, in, mail.ID, mail.lease, `[[status]] = {:status}, [[lease_token]] = '', [[lease_until]] = 0,
			[[error_code]] = {:code}, [[settled_at]] = {:settled}`, dbx.Params{"status": status, "code": code, "settled": now.UnixMilli()}); errors.Is(err, errMailMoved) {
			return nil
		} else if err != nil {
			return err
		}
		if outbox.queue.Behind.Settled == nil {
			return nil
		}
		return outbox.queue.Behind.Settled(ctx, in, mail.ID, status == "sent" || code == MailUncertain)
	})
}

// errMailMoved is a mail's row that isn't as the line left it: its service
// dropped it meanwhile.
var errMailMoved = errors.New("delivery: a queued mail's row changed while the line held it")

// changeBehind writes a mail's row, which is still as the line left it: held
// by lease, or, with none, waiting.
func (outbox *MailOutbox) changeBehind(ctx context.Context, in Store, id, lease, set string, values dbx.Params) error {
	values["id"], values["lease"], values["now"] = id, lease, time.Now().UnixMilli()
	result, err := in.DB().NewQuery(`UPDATE ` + outbox.table() + ` SET ` + set + `, [[updated_at]] = MAX([[updated_at]], {:now})
		WHERE [[notification_id]] = {:id} AND [[lease_token]] = {:lease} AND [[status]] IN ('pending', 'claimed')`).
		WithContext(ctx).Bind(values).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return errors.Join(errMailMoved, err)
	}
	return nil
}
