package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// A service mails its invitation to an address through its own outbox
// (delivery's mail_address.go), and the server settles the mail as it goes.
// The mail carries the link with the mark that proves the address
// (invitation_mail_mark.go), as the documents' invitation mails do; and it
// counts toward the limits those keep (invitation_mail_line.go) — so many an
// hour from one sender, more from one letting people in as the owner of what
// it is to (account.AddressInvitation.ByOwner), and so many a day to one
// address, whichever service or page each was from — so no service mails
// anyone at will: one past them keeps its place in its sender's line, and its
// outbox asks again then. An invitation is mailed once, as the documents' is;
// one that fails is tried again by the same outbox item. A notice to the one
// invited, of what waits for them (delivery.AddressMail.Notice), goes while
// the invitation works, a day at least after the last mail to it, within
// the same limits — and leaves the invitation's own mailing to its item.

// inviteNoticeEvery is how long after the last mail an invitation's address
// may hear again, of what waits for the one invited.
const inviteNoticeEvery = 24 * time.Hour

// settleServiceInvitationMail is the link the mail of a service's invitation
// carries, or why it is held back, and until when.
func settleServiceInvitationMail(ctx context.Context, app core.App, mail delivery.AddressMail, now time.Time) (delivery.AddressMailSettled, error) {
	// One the service made itself, to another organization's person, goes with its own link.
	if mail.By != "" {
		return settleOutsideInvitationMail(ctx, app, mail, now)
	}
	link, token, found := strings.Cut(mail.Invitation, "#invitation=")
	if !found || !strings.HasPrefix(token, serviceInvitationTokenPrefix) {
		return delivery.AddressMailSettled{Held: delivery.InvitationGone}, nil
	}
	item := mail.Outbox + " " + mail.ID
	held, until := "", time.Time{}
	err := app.RunInTransaction(func(txApp core.App) error {
		invitation, err := loadServiceInvitation(txApp, token)
		if errors.Is(err, errSignupInvitationInvalid) {
			held = delivery.InvitationGone
			return nil
		}
		if err != nil {
			return err
		}
		if invitation.Email == "" || invitation.Email != mail.Address || invitation.ExpiresAt <= now.UnixMilli() {
			held = delivery.InvitationGone
			return nil
		}
		mailedBy, mailedAt := "", int64(0)
		if err := txApp.DB().NewQuery(`SELECT [[mailed_item]], ifnull([[mailed_at]], 0) FROM {{`+serviceInvitationsTable+`}} WHERE [[token_hash]] = {:hash}`).
			WithContext(ctx).Bind(dbx.Params{"hash": invitation.TokenHash}).Row(&mailedBy, &mailedAt); err != nil {
			return err
		}
		// Its own item asks again for one tried before, or whose turn it is.
		if mailedBy != "" && mailedBy != item && !mail.Notice {
			held = delivery.InvitationMailed
			return nil
		}
		place, waiting, err := inviteMailPlace(txApp, serviceInviteMailKind(invitation), invitation.InviterID, invitation.Email, invitation.TokenHash, now)
		if err != nil {
			return err
		}
		if mail.Notice && mailedAt > 0 {
			place = max(place, time.UnixMilli(mailedAt).Add(inviteNoticeEvery).UnixMilli())
		}
		if place > now.UnixMilli() {
			held = delivery.InvitationMailLimited
			// Past a full line the mail isn't sent, as the documents'.
			if mailedBy == "" && waiting >= inviteMailLineMost {
				return nil
			}
			until = time.UnixMilli(place)
			// A notice keeps no place in the line: asked again then, it counts
			// from the last mail that went.
			if mail.Notice {
				return nil
			}
		}
		if mail.Notice {
			// The invitation's own item keeps its mailing.
			item = mailedBy
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{` + serviceInvitationsTable + `}} SET [[mailed_item]] = {:item}, [[mailed_at]] = {:at}
			WHERE [[token_hash]] = {:hash}`).WithContext(ctx).
			Bind(dbx.Params{"item": item, "at": max(place, now.UnixMilli()), "hash": invitation.TokenHash}).Execute()
		return err
	})
	if err != nil || held != "" {
		return delivery.AddressMailSettled{Held: held, Until: until}, err
	}
	marked, err := mailedInvitationCode(app, token)
	if err != nil {
		return delivery.AddressMailSettled{}, err
	}
	return delivery.AddressMailSettled{Link: link + "#invitation=" + marked}, nil
}
