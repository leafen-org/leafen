package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The limits on invitation mail — so many an hour from one inviter, more from
// a workspace's owner into it, a service's own owner too (inviteMailLimitOf),
// so many a day to one address, whichever page, workspace or service each was
// from — keep anyone from mailing at will, and lose no one's invitation: one
// past them waits in its inviter's line, kept in its row, and goes as those before
// it leave the hour (a company of a hundred invited at once had mail for the
// first twenty, the rest never told). It waits as any queued mail does, its
// status pending and its time the one it goes at, with the limits as its
// reason, which every place that shows the invitation says with that time.
// One cancelled or taken up meanwhile leaves the line, those behind it
// moving up (keepInviteMailLine).
//
// What counts is when each mail goes: the time its row keeps — when it is
// due, then when it went —, so a mail counts in the hour it goes in, not the
// one it was asked for in.

const (
	// inviteMailsAnHour is how many invitation mails one person sends an hour
	// of pages shared and of services' invitations anyone may send.
	inviteMailsAnHour = 20
	// ownerInviteMailsAnHour is how many a workspace's owner sends an hour
	// into it — people invited, added, or brought by a move from Notion, and
	// a service's own workspace's owner inviting to it: the server, or the
	// service, already trusts them to let people in, and a company of a
	// hundred hears within the hour rather than over five.
	ownerInviteMailsAnHour   = 100
	inviteMailsPerAddressDay = 3
	// inviteMailLineMost is how many of one inviter's mails wait under one
	// limit: past it one isn't sent at all, and who invited hands its link on.
	inviteMailLineMost = maxWorkspaceMemberInvitations
)

// inviteMailKind is what an invitation's mail is of: a page shared, a
// workspace's invitation or someone added to it, a service's invitation —
// one its owner lets people in by apart (serviceInviteMailKind).
type inviteMailKind string

const (
	inviteMailPage         inviteMailKind = "page"
	inviteMailWorkspace    inviteMailKind = "workspace"
	inviteMailAdded        inviteMailKind = "added"
	inviteMailService      inviteMailKind = "service"
	inviteMailServiceOwner inviteMailKind = "service_owner"
	// inviteMailOutside is a service's invitation to someone of another
	// organization, whose link lets no one in here (outside_invitation_mails.go).
	inviteMailOutside inviteMailKind = "outside"
)

// inviteMailLimit is the hourly limit one inviter's mails keep and the kinds
// it counts.
type inviteMailLimit struct {
	perHour int
	kinds   []inviteMailKind
}

var (
	ownerInviteMails  = inviteMailLimit{perHour: ownerInviteMailsAnHour, kinds: []inviteMailKind{inviteMailWorkspace, inviteMailAdded, inviteMailServiceOwner}}
	anyoneInviteMails = inviteMailLimit{perHour: inviteMailsAnHour, kinds: []inviteMailKind{inviteMailPage, inviteMailService, inviteMailOutside}}
	// everyInviteMail is what an address's daily limit counts.
	everyInviteMail = []inviteMailKind{inviteMailPage, inviteMailWorkspace, inviteMailAdded, inviteMailService, inviteMailServiceOwner, inviteMailOutside}
)

// inviteMailLimitOf is the hourly limit a mail keeps, by who sends it and
// where to: a workspace's invitations and additions are its owner's into it —
// only an owner makes them (admitWorkspaceMember) —, and so is a service's
// invitation its service says its owner lets people in by
// (account.AddressInvitation.ByOwner); a page's share, any other service's
// invitation and one to another organization's person anyone's. Each counts only the inviter's mails under
// it, so a hundred members invited hold back no page shared in that hour.
func inviteMailLimitOf(kind inviteMailKind) inviteMailLimit {
	if kind == inviteMailWorkspace || kind == inviteMailAdded || kind == inviteMailServiceOwner {
		return ownerInviteMails
	}
	return anyoneInviteMails
}

// serviceInviteMailKind is the kind of a service's invitation's mail: an
// owner's letting people in, or anyone's.
func serviceInviteMailKind(invitation serviceInvitation) inviteMailKind {
	if invitation.ByOwner {
		return inviteMailServiceOwner
	}
	return inviteMailService
}

// inviteEmailRateLimited is the reason an invitation's mail keeps while the
// limits hold it back: waiting in line while its mail is pending, else not
// sent.
const inviteEmailRateLimited = "rate_limited"

// inviteMailStart is how an invitation's mail starts.
type inviteMailStart struct {
	// Status is "pending" where the mail goes, now or in its turn, "none"
	// where it doesn't: the server sends no mail, or its inviter's line is full.
	Status string
	// Reason is inviteEmailRateLimited where the limits hold it back.
	Reason string
	// At is when a pending one goes.
	At int64
}

// inviteEmailStart is how the mail of a new invitation of the kind starts.
func inviteEmailStart(app core.App, kind inviteMailKind, inviterID, email string, now time.Time) (inviteMailStart, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil || !notificationEmailConfigured(settings) {
		return inviteMailStart{Status: "none", At: now.UnixMilli()}, err
	}
	place, waiting, err := inviteMailPlace(app, kind, inviterID, email, "", now)
	switch {
	case err != nil:
		return inviteMailStart{}, err
	case place <= now.UnixMilli():
		return inviteMailStart{Status: "pending", At: now.UnixMilli()}, nil
	case waiting >= inviteMailLineMost:
		return inviteMailStart{Status: "none", Reason: inviteEmailRateLimited, At: now.UnixMilli()}, nil
	}
	return inviteMailStart{Status: "pending", Reason: inviteEmailRateLimited, At: place}, nil
}

// inviteMailPlace is when a mail of the kind from the inviter to the address
// may go, now the soonest, behind those waiting under its limit; and how many
// wait. A service's mail asking again doesn't count itself: except names its
// invitation.
func inviteMailPlace(app core.App, kind inviteMailKind, inviterID, email, except string, now time.Time) (int64, int, error) {
	limit := inviteMailLimitOf(kind)
	byInviter, err := inviteMailTimes(app, inviteMailsFrom, inviterID, limit.kinds, except, now.Add(-time.Hour), true)
	if err != nil {
		return 0, 0, err
	}
	toAddress, err := inviteMailTimes(app, inviteMailsTo, email, everyInviteMail, except, now.Add(-24*time.Hour), true)
	if err != nil {
		return 0, 0, err
	}
	gone, _ := slices.BinarySearch(byInviter, now.UnixMilli()+1)
	return inviteMailTime(byInviter, limit.perHour, toAddress, now.UnixMilli()), len(byInviter) - gone, nil
}

// inviteMailTime is the first time from `from` on that keeps both limits,
// given when the inviter's mails under its limit of perHour and the
// address's go, in order.
func inviteMailTime(byInviter []int64, perHour int, toAddress []int64, from int64) int64 {
	for at := from; ; {
		next := firstTimeUnder(toAddress, inviteMailsPerAddressDay, 24*time.Hour,
			firstTimeUnder(byInviter, perHour, time.Hour, at))
		if next == at {
			return at
		}
		at = next
	}
}

// firstTimeUnder is the first time from `from` on with fewer than limit of
// the times, in order, in the span before it.
func firstTimeUnder(times []int64, limit int, span time.Duration, from int64) int64 {
	for at := from; ; {
		past, _ := slices.BinarySearch(times, at+1)
		if past < limit || times[past-limit] <= at-span.Milliseconds() {
			return at
		}
		at = times[past-limit] + span.Milliseconds()
	}
}

// inviteMailsOf is whose mails inviteMailTimes reads: an inviter's, or those
// to an address.
type inviteMailsOf int

const (
	inviteMailsFrom inviteMailsOf = iota
	inviteMailsTo
)

// inviteMailTimes is when the invitation mails of the kinds of an inviter,
// or to an address, went or go, after since, in order: of pages, of
// workspaces and of people added to one, and of the services beside them
// (service_invitations_mail.go, outside_invitation_mails.go). A mail skipped
// went nowhere and isn't counted; those in line are where asked.
func inviteMailTimes(app core.App, of inviteMailsOf, whose string, kinds []inviteMailKind, except string, since time.Time, waiting bool) ([]int64, error) {
	page, workspace, added, service := "[[inviter_id]]", "[[inviter_id]]", "[[actor_id]] = {:whose}", "[[inviter_id]]"
	if of == inviteMailsTo {
		whose = normalizePageShareEmail(whose)
		page, workspace, service = "[[recipient_email]]", "[[email]]", "[[email]]"
		// The account by its lowered address's index (appPeopleWithEmail).
		added = "[[user_id]] IN (SELECT [[id]] FROM {{users}} WHERE lower(trim([[email]])) = {:whose})"
	}
	counted := func(status, reason string) string {
		return "[[" + status + "]] IN ('pending', 'sent', 'failed') AND ({:waiting} OR NOT " + inviteMailWaitingSQL(status, reason) + ")"
	}
	// A mail settled before its row kept when it went counts from when it was asked for.
	sqlOf := map[inviteMailKind]string{
		inviteMailPage: `SELECT CASE WHEN [[next_attempt_at]] > 0 THEN [[next_attempt_at]] ELSE [[created_at]] END AS [[at]]
			FROM {{leafen_page_invite_emails}} WHERE ` + page + ` = {:whose} AND ` + counted("status", "error_code"),
		inviteMailWorkspace: `SELECT CASE WHEN [[mail_next_at]] > 0 THEN [[mail_next_at]] ELSE [[created_at]] END AS [[at]]
			FROM {{leafen_workspace_invitations}} WHERE ` + workspace + ` = {:whose} AND ` + counted("mail_status", "mail_error"),
		inviteMailAdded: `SELECT CASE WHEN [[mail_next_at]] > 0 THEN [[mail_next_at]] ELSE [[created]] END AS [[at]]
			FROM {{leafen_workspace_membership_notifications}} WHERE ` + added + ` AND ` + counted("mail_status", "mail_error"),
		inviteMailService:      serviceInviteMailsSQL(service, false),
		inviteMailServiceOwner: serviceInviteMailsSQL(service, true),
		inviteMailOutside:      outsideInvitationMailsSQL(service),
	}
	parts := []string{}
	for _, kind := range kinds {
		parts = append(parts, sqlOf[kind])
	}
	times := []int64{}
	err := app.DB().NewQuery(`SELECT [[at]] FROM (` + strings.Join(parts, " UNION ALL ") + `) WHERE [[at]] > {:since} ORDER BY [[at]]`).
		Bind(dbx.Params{"whose": whose, "except": except, "since": since.UnixMilli(), "waiting": waiting}).Column(&times)
	return times, err
}

// serviceInviteMailsSQL reads when the services' invitations' mails went, of
// the inviter or to the address the column whose names: an owner's letting
// people in, or anyone's.
func serviceInviteMailsSQL(whose string, byOwner bool) string {
	owner := "0"
	if byOwner {
		owner = "1"
	}
	return `SELECT [[mailed_at]] AS [[at]] FROM {{` + serviceInvitationsTable + `}}
			WHERE ` + whose + ` = {:whose} AND [[mailed_at]] > 0 AND [[token_hash]] != {:except} AND [[by_owner]] = ` + owner
}

// inviteMailWaitingSQL is a row whose mail waits in line, in a table that
// keeps it in these columns.
func inviteMailWaitingSQL(status, reason string) string {
	return "([[" + status + "]] = 'pending' AND [[" + reason + "]] = '" + inviteEmailRateLimited + "')"
}

// inviteMailWaitsUntil is when an invitation's mail, waiting in line, goes;
// 0 for one that doesn't wait.
func inviteMailWaitsUntil(status, reason string, at int64) int64 {
	if status != "pending" || reason != inviteEmailRateLimited {
		return 0
	}
	return at
}

// waitingInviteMail is one mail in line: its kind's table and its own key.
type waitingInviteMail struct {
	Kind     inviteMailKind `db:"kind"`
	ID       string         `db:"id"`
	MemberID string         `db:"member_id"`
	Inviter  string         `db:"inviter"`
	Email    string         `db:"email"`
	At       int64          `db:"at"`
	Ended    string         `db:"ended"`
	// Workspace is a page mail's page's, whose share window says when it
	// goes, or a workspace invitation's, whose row in its People does.
	Workspace string `db:"workspace"`
}

// setInviteMailSQL writes a mail in line by its kind: where the mail's row is
// and what its columns are named.
var setInviteMailSQL = map[inviteMailKind]string{
	inviteMailPage: `UPDATE {{leafen_page_invite_emails}} SET [[status]] = {:status}, [[error_code]] = {:reason}, [[next_attempt_at]] = {:at}
		WHERE [[id]] = {:id} AND ` + inviteMailWaitingSQL("status", "error_code"),
	inviteMailWorkspace: `UPDATE {{leafen_workspace_invitations}} SET [[mail_status]] = {:status}, [[mail_error]] = {:reason}, [[mail_next_at]] = {:at}
		WHERE [[id]] = {:id} AND ` + inviteMailWaitingSQL("mail_status", "mail_error"),
	inviteMailAdded: `UPDATE {{leafen_workspace_membership_notifications}} SET [[mail_status]] = {:status}, [[mail_error]] = {:reason}, [[mail_next_at]] = {:at}
		WHERE [[workspace_id]] = {:id} AND [[user_id]] = {:member} AND ` + inviteMailWaitingSQL("mail_status", "mail_error"),
}

// keepInviteMailLine keeps every inviter's line as a turn of the mail
// begins: those whose turn it is are let go — no more than the limits take
// from now, however long the server was down —, those whose invitation ended
// leave it, and the rest keep their order, moved up where a place came free
// (or where their limit grew).
func keepInviteMailLine(ctx context.Context, app core.App, now time.Time) error {
	line := []waitingInviteMail{}
	if err := app.DB().NewQuery(`
		SELECT 'page' AS [[kind]], [[mail]].[[id]] AS [[id]], '' AS [[member_id]], [[mail]].[[inviter_id]] AS [[inviter]],
			[[mail]].[[recipient_email]] AS [[email]], [[mail]].[[next_attempt_at]] AS [[at]], [[mail]].[[created_at]] AS [[created]],
			CASE WHEN EXISTS (SELECT 1 FROM {{leafen_page_permissions}} WHERE [[id]] = [[mail]].[[share_id]]) THEN '' ELSE 'share_removed' END AS [[ended]],
			[[mail]].[[workspace_id]] AS [[workspace]]
			FROM {{leafen_page_invite_emails}} [[mail]] WHERE ` + inviteMailWaitingSQL("status", "error_code") + `
		UNION ALL SELECT 'workspace', [[id]], '', [[inviter_id]], [[email]], [[mail_next_at]], [[created_at]],
			CASE WHEN [[status]] = 'pending' THEN '' ELSE 'invitation_settled' END, [[workspace_id]]
			FROM {{leafen_workspace_invitations}} WHERE ` + inviteMailWaitingSQL("mail_status", "mail_error") + `
		UNION ALL SELECT 'added', [[added]].[[workspace_id]], [[added]].[[user_id]], [[added]].[[actor_id]], lower([[person]].[[email]]),
			[[added]].[[mail_next_at]], [[added]].[[created]], '', ''
			FROM {{leafen_workspace_membership_notifications}} [[added]] JOIN {{users}} [[person]] ON [[person]].[[id]] = [[added]].[[user_id]]
			WHERE ` + inviteMailWaitingSQL("mail_status", "mail_error") + `
		ORDER BY [[created]], [[id]], [[member_id]]
	`).WithContext(ctx).All(&line); err != nil || len(line) == 0 {
		return err
	}
	type change struct {
		mail           waitingInviteMail
		status, reason string
		at             int64
	}
	changes := []change{}
	nowMillis := now.UnixMilli()
	// When each inviter's mails under each limit go, and those of the line to each address.
	type under struct {
		inviter string
		perHour int
	}
	taken, placed := map[under][]int64{}, map[string][]int64{}
	for _, mail := range line {
		if err := ctx.Err(); err != nil {
			return err
		}
		if mail.Ended != "" {
			changes = append(changes, change{mail: mail, status: "skipped", reason: mail.Ended})
			continue
		}
		limit := inviteMailLimitOf(mail.Kind)
		whose := under{inviter: mail.Inviter, perHour: limit.perHour}
		times, read := taken[whose]
		if !read {
			var err error
			if times, err = inviteMailTimes(app, inviteMailsFrom, mail.Inviter, limit.kinds, "", now.Add(-time.Hour), false); err != nil {
				return err
			}
		}
		at := inviteMailTime(times, limit.perHour, nil, nowMillis)
		// The address's own limit is asked where it can matter: of a mail
		// about to go, and of one kept past its inviter's place.
		if at <= nowMillis || at < mail.At {
			toAddress, err := inviteMailTimes(app, inviteMailsTo, mail.Email, everyInviteMail, "", now.Add(-24*time.Hour), false)
			if err != nil {
				return err
			}
			toAddress = append(toAddress, placed[mail.Email]...)
			slices.Sort(toAddress)
			at = inviteMailTime(times, limit.perHour, toAddress, at)
		}
		place, _ := slices.BinarySearch(times, at)
		taken[whose] = slices.Insert(times, place, at)
		placed[mail.Email] = append(placed[mail.Email], at)
		if at <= nowMillis {
			changes = append(changes, change{mail: mail, status: "pending", at: nowMillis})
		} else if at != mail.At {
			changes = append(changes, change{mail: mail, status: "pending", reason: inviteEmailRateLimited, at: at})
		}
	}
	if len(changes) == 0 {
		return nil
	}
	// Each is written only while its mail still waits. A page's mail let go or
	// moved changes what its share window says of it — when it goes —, which
	// the open screens of its workspace hear as a change of its sharing
	// (page_share_invite_emails.go); a workspace invitation's, what its row
	// in the workspace's People says, which they hear as a change of its
	// People (workspace_invitations_follow.go). One whose share or invitation
	// ended left the window or the list with it.
	tell := map[inviteMailKind]func(core.App, string){
		inviteMailPage: notePageSharingChangedAfterCommit, inviteMailWorkspace: noteWorkspaceInvitationsChangedAfterCommit,
	}
	return app.RunInTransaction(func(txApp core.App) error {
		told := map[waitingInviteMail]bool{}
		for _, change := range changes {
			result, err := txApp.DB().NewQuery(setInviteMailSQL[change.mail.Kind]).WithContext(ctx).Bind(dbx.Params{
				"status": change.status, "reason": change.reason, "at": change.at, "id": change.mail.ID, "member": change.mail.MemberID,
			}).Execute()
			if err != nil {
				return err
			}
			place := waitingInviteMail{Kind: change.mail.Kind, Workspace: change.mail.Workspace}
			if written, _ := result.RowsAffected(); written > 0 && tell[place.Kind] != nil && change.mail.Ended == "" && !told[place] {
				told[place] = true
				tell[place.Kind](txApp, place.Workspace)
			}
		}
		return nil
	})
}
