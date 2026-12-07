package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionMarkdownInvitee names a mention of someone invited who has no
// account yet — the screen's "@" menu offers a page's guests waiting on
// their invitation, by their address — as a person value names them
// (notionPeopleValueInviteeObject, as Notion's people read an address
// invited, seen 2026-11-12): while the address holds the workspace's
// invitation, by it, after the ID for a reader of people's emails and as
// the name, so an agent reads whom it names as the screen shows them; once
// an account proved it, as that account (account); otherwise by the ID
// alone. found is false for an ID that is no invitee's of the workspace.
func notionMarkdownInvitee(
	app core.App, workspaceID, userID string, noPeople bool, emailed func(string) bool, failed *error,
) (address, name, account string, found bool) {
	if !peopleValueInviteeIDShape(userID) {
		return "", "", "", false
	}
	invitees, err := loadPeopleValueInvitees(app, workspaceID, []string{userID})
	if err != nil {
		if *failed == nil {
			*failed = err
		}
		return "", "", "", false
	}
	invitee, found := invitees[userID]
	if !found {
		return "", "", "", false
	}
	if invitee.AccountID != "" {
		return "", "", invitee.AccountID, true
	}
	address = "user://" + invitee.ID
	if noPeople || !invitee.Invited || !emailed(userID) {
		return address, "", "", true
	}
	return address + "/" + invitee.Email, invitee.Email, "", true
}

// mentionedInvitee is the invitee of the workspace an ID written in a
// mention names, as the screen's "@" menu offers them: one whose address
// still holds the workspace's invitation, or whose account proved it
// (AccountID, the person the mention then names); false for any other ID.
func mentionedInvitee(app core.App, workspaceID, id string) (peopleValueInvitee, bool, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if !peopleValueInviteeIDShape(id) {
		return peopleValueInvitee{}, false, nil
	}
	invitees, err := loadPeopleValueInvitees(app, workspaceID, []string{id})
	if err != nil {
		return peopleValueInvitee{}, false, err
	}
	invitee, found := invitees[id]
	return invitee, found && (invitee.Invited || invitee.AccountID != ""), nil
}

// mentionedInviteeWords are the words a mention of an invitee is kept with:
// "@" and their address, as the screen's mention of one reads.
func mentionedInviteeWords(invitee peopleValueInvitee) string {
	return "@" + invitee.Email
}
