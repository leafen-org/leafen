package delivery

import (
	"context"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Mail to an address, not a person: to someone who may have no account here.
// A service queues it in its own mail outbox beside its mail to people
// (Queued.Address), and it goes by the same rules — asked about once more as
// it falls due (Letter), a refused mail tried again a few times, one whose
// fate is unknown never twice — but that each item is a mail of its own,
// never gathered with another to the same address.
//
// What may go to an address the server settles as it goes: so far an
// invitation the server made the service a link for
// (account.Checks.InviteAddress), and that still works — the invitation
// itself, or a notice to the one invited of what waits for them, which
// carries its link (AddressMail.Notice). The service writes
// that link in the mail and names it (Mail.Invitation), and the server puts
// in its place the one that proves the address — which only the mailbox it
// reached then holds, the service never — and holds the mail back past the
// limits every invitation mail of the server counts toward, per sender and
// per address: it waits its turn in the outbox, where it is asked about
// again. Whether the address has an account here neither the mail nor what
// becomes of it says. Besides, an invitation the service makes itself, to
// someone of another organization who takes it where they work — whose
// link lets no one in here (Mail.InvitationBy): its link goes as it is, and
// it keeps the same limits, as one of its sender's.

// AddressMail is a mail to an address as it goes, which the server settles
// (Config.Invite).
type AddressMail struct {
	// Outbox and ID name the queued item, the same on each try.
	Outbox, ID string
	Address    string
	// Invitation is the link the service wrote in the mail.
	Invitation string
	// Notice says it is a notice to the one invited, of what waits for them
	// (Mail.InvitationNotice), not the invitation itself: it never takes the
	// invitation's own mailing, and goes again, but not often.
	Notice bool
	// By is the account that sends an invitation the service made itself,
	// whose link lets no one into this server (Mail.InvitationBy); "" for
	// one the server made.
	By string
}

// AddressMailSettled is what the server makes of a mail to an address.
type AddressMailSettled struct {
	// Link is the link the mail carries in the place of its own, where it goes.
	Link string
	// Held is why it doesn't, one of the reasons below.
	Held string
	// Until is when a mail held back is asked about again, zero for one that
	// never goes.
	Until time.Time
}

// The reasons a mail to an address is held back with, in its row's
// error_code, besides those of any mail: its row settled skipped, or pending
// still where it waits its turn.
const (
	// InvitationGone: the mail names no invitation to its address that still
	// works.
	InvitationGone = "invitation_gone"
	// InvitationMailed: the invitation was mailed already, by another item;
	// one made anew, under another ID, is mailed again.
	InvitationMailed = "invitation_mailed"
	// InvitationMailLimited: the server's limits on invitation mails hold it
	// back: while its row is pending it waits its turn, and goes at the row's
	// next_attempt_at; a row skipped with it never goes. The sender is told
	// either, as the link can be handed over another way meanwhile.
	InvitationMailLimited = "rate_limited"
)

// errAddressQueued is an item that names a person and an address, or an
// address that is none.
var errAddressQueued = errors.New("delivery: a queued mail goes to a person or to one mail address")

// mailRecipientKey is what the outbox keeps of who a queued mail is for, in
// its user_id: a person's ID, or an address, which holds an "@" as no ID
// does.
func mailRecipientKey(item Queued) (string, error) {
	address := strings.ToLower(strings.TrimSpace(item.Address))
	switch {
	case address == "":
		return item.UserID, nil
	case item.UserID == "" && isMailAddress(address):
		return address, nil
	}
	return "", errAddressQueued
}

func isMailAddress(recipient string) bool { return strings.Contains(recipient, "@") }

// recipientOf is the address a queued mail goes to: the address it is for,
// or its person's — or why none is mailed.
func (outbox *MailOutbox) recipientOf(ctx context.Context, userID string) (address, unreachable string, err error) {
	if isMailAddress(userID) {
		return userID, "", nil
	}
	people := outbox.server.config.People
	address, err = people.MailAddress(ctx, userID)
	if err != nil {
		return "", "", err
	}
	if address = strings.TrimSpace(address); address == "" {
		return "", "recipient_missing", nil
	}
	if active, err := people.MayAct(ctx, userID); err != nil {
		return "", "", err
	} else if !active {
		return "", "recipient_inactive", nil
	}
	return address, "", nil
}

// queuedOf is a stored item as its service reads it.
func queuedOf(row storedMail) Queued {
	item := Queued{ID: row.NotificationID, Place: row.WorkspaceID, Attempts: row.Attempts}
	if isMailAddress(row.UserID) {
		item.Address = row.UserID
	} else {
		item.UserID = row.UserID
	}
	return item
}

// inviteByMail has the server settle a mail to an address as it goes: the
// mail with the link that proves the address, or why it isn't sent, and until
// when.
func (outbox *MailOutbox) inviteByMail(ctx context.Context, row storedMail, mail Mail, now time.Time) (Mail, AddressMailSettled, error) {
	invite := outbox.server.config.Invite
	if invite == nil || mail.Invitation == "" {
		return mail, AddressMailSettled{Held: InvitationGone}, nil
	}
	settled, err := invite(ctx, AddressMail{
		Outbox: outbox.queue.Table, ID: row.NotificationID, Address: row.UserID, Invitation: mail.Invitation, Notice: mail.InvitationNotice,
		By: mail.InvitationBy,
	}, now)
	if err != nil || settled.Held != "" {
		return mail, settled, err
	}
	proving := func(text string) string { return strings.ReplaceAll(text, mail.Invitation, settled.Link) }
	mail.Plain, mail.Body, mail.Action.URL = proving(mail.Plain), proving(mail.Body), proving(mail.Action.URL)
	return mail, settled, nil
}

// holdBack settles a mail to an address the server held back: skipped, or
// waiting for its turn, its tries as they were.
func (outbox *MailOutbox) holdBack(ctx context.Context, lease string, row storedMail, settled AddressMailSettled, now time.Time) error {
	if settled.Until.IsZero() {
		return outbox.settle(ctx, lease, []storedMail{row}, "skipped", settled.Held, now)
	}
	_, err := outbox.queue.Store.DB().NewQuery(`
		UPDATE ` + outbox.table() + `
		SET [[status]] = 'pending', [[next_attempt_at]] = MAX([[due_at]], {:until}), [[error_code]] = {:reason},
			[[lease_token]] = '', [[lease_until]] = 0, [[updated_at]] = MAX([[created_at]], {:now})
		WHERE [[notification_id]] = {:id} AND [[status]] = 'claimed' AND [[lease_token]] = {:lease}
	`).WithContext(ctx).Bind(dbx.Params{
		"until": settled.Until.UnixMilli(), "reason": settled.Held, "id": row.NotificationID, "lease": lease, "now": now.UnixMilli(),
	}).Execute()
	return err
}
