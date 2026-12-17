package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// An invitation a service makes itself, to someone of another organization
// who takes it where they work — the messenger's channel shared with another
// company, its direct messages with someone of one —, is mailed to them too
// (delivery.Mail.InvitationBy). Its link is the service's own and lets no one
// into this server, so it goes as it is; but the mail keeps the limits every
// invitation mail keeps (invitation_mail_line.go) — so many an hour from one
// sender, as anyone's, and so many a day to one address, whichever page,
// workspace or service each was from —, so no service mails anyone at will by
// it. When each went is kept here, a row a mail, for a day: no longer than
// the limits look back.

const outsideInvitationMailsTable = "leafen_outside_invitation_mails"

// Migration 995 keeps when the invitations to other organizations' people
// were mailed.
var outsideInvitationMailsSchema = []string{
	"CREATE TABLE `leafen_outside_invitation_mails` (" +
		"`item` TEXT PRIMARY KEY NOT NULL CHECK (length(`item`) BETWEEN 1 AND 300), " +
		"`inviter_id` TEXT NOT NULL CHECK (`inviter_id` <> ''), " +
		"`email` TEXT NOT NULL CHECK (`email` <> '' AND length(`email`) <= 320 AND `email` = lower(trim(`email`))), " +
		"`mailed_at` INTEGER NOT NULL CHECK (`mailed_at` > 0), " +
		"`created_at` INTEGER NOT NULL CHECK (`created_at` > 0))",
	"CREATE INDEX `idx_leafen_outside_invitation_mails_inviter` ON `leafen_outside_invitation_mails` (`inviter_id`, `mailed_at`)",
	"CREATE INDEX `idx_leafen_outside_invitation_mails_email` ON `leafen_outside_invitation_mails` (`email`, `mailed_at`)",
}

func ensureNativeOutsideInvitationMailsSchema(app core.App) error {
	for _, statement := range outsideInvitationMailsSchema {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeOutsideInvitationMailsSchema(app)
}

func validateNativeOutsideInvitationMailsSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info('" + outsideInvitationMailsTable + "') " +
		"WHERE `name` IN ('item', 'inviter_id', 'email', 'mailed_at', 'created_at') AND `notnull` = 1").Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM `sqlite_master` WHERE `type` = 'index' AND `name` IN " +
		"('idx_leafen_outside_invitation_mails_inviter', 'idx_leafen_outside_invitation_mails_email')").Row(&indexes); err != nil {
		return err
	}
	if columns != 5 || indexes != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// outsideInvitationMailsSQL reads when the invitations to other
// organizations' people were mailed, of the inviter or to the address the
// column whose names; one asking again doesn't count itself (except).
func outsideInvitationMailsSQL(whose string) string {
	return `SELECT [[mailed_at]] AS [[at]] FROM {{` + outsideInvitationMailsTable + `}}
			WHERE ` + whose + ` = {:whose} AND [[item]] != {:except}`
}

// settleOutsideInvitationMail is whether the mail of an invitation a service
// made itself goes, with its own link, or why it is held back, and until
// when. Its item keeps its place in its sender's line: asked again, in its
// turn or after a refused try, it goes then.
func settleOutsideInvitationMail(ctx context.Context, app core.App, mail delivery.AddressMail, now time.Time) (delivery.AddressMailSettled, error) {
	address := normalizePageShareEmail(mail.Address)
	// A link of the server's own invitation never goes as one of these.
	if mail.Invitation == "" || strings.Contains(mail.Invitation, "#invitation=") || address == "" {
		return delivery.AddressMailSettled{Held: delivery.InvitationGone}, nil
	}
	item := mail.Outbox + " " + mail.ID
	held, until := "", time.Time{}
	err := app.RunInTransaction(func(txApp core.App) error {
		// The sender's limit counts an account's mails: one no account sends goes nowhere.
		var accounts int
		if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{users}} WHERE [[id]] = {:by}`).WithContext(ctx).
			Bind(dbx.Params{"by": mail.By}).Row(&accounts); err != nil {
			return err
		}
		if accounts == 0 {
			held = delivery.InvitationGone
			return nil
		}
		var kept int64
		err := txApp.DB().NewQuery(`SELECT [[mailed_at]] FROM {{` + outsideInvitationMailsTable + `}} WHERE [[item]] = {:item}`).
			WithContext(ctx).Bind(dbx.Params{"item": item}).Row(&kept)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		place, waiting, err := inviteMailPlace(txApp, inviteMailOutside, mail.By, address, item, now)
		if err != nil {
			return err
		}
		if place > now.UnixMilli() {
			held = delivery.InvitationMailLimited
			// Past a full line the mail isn't sent, as the documents'.
			if kept == 0 && waiting >= inviteMailLineMost {
				return nil
			}
			until = time.UnixMilli(place)
		}
		// Those older than the limits look back leave, a few each time.
		if _, err := txApp.DB().NewQuery(`DELETE FROM {{` + outsideInvitationMailsTable + `}} WHERE [[rowid]] IN (
			SELECT [[rowid]] FROM {{` + outsideInvitationMailsTable + `}} WHERE [[mailed_at]] <= {:past} ORDER BY [[mailed_at]] LIMIT 100)`).
			WithContext(ctx).Bind(dbx.Params{"past": now.Add(-24 * time.Hour).UnixMilli()}).Execute(); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`INSERT INTO {{` + outsideInvitationMailsTable + `}}
			([[item]], [[inviter_id]], [[email]], [[mailed_at]], [[created_at]]) VALUES ({:item}, {:by}, {:email}, {:at}, {:now})
			ON CONFLICT ([[item]]) DO UPDATE SET [[mailed_at]] = excluded.[[mailed_at]]`).WithContext(ctx).Bind(dbx.Params{
			"item": item, "by": mail.By, "email": address, "at": max(place, now.UnixMilli()), "now": now.UnixMilli(),
		}).Execute()
		return err
	})
	if err != nil || held != "" {
		return delivery.AddressMailSettled{Held: held, Until: until}, err
	}
	return delivery.AddressMailSettled{Link: mail.Invitation}, nil
}
