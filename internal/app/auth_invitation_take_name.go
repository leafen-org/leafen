package app

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/unicode/norm"
)

// An invitation by name opened by an account already on the server is that
// account's to take when it names the account, so an account signed in
// accepts the invitation sent to it (2026-12-02: someone with an
// account here, signed in or signing in through the invitation's "I already
// have an account here", had no way into the workspace — the link refused
// the account it named and was left unspent). The name the owner wrote is
// the person the invitation is for, written as the owner knows them: an
// account whose name holds it, or that it holds — "Jignesh" for "Jignesh
// Shah", or the other way round (2026-12-03: someone signed in as their full
// name was told an invitation to their first name would make a new
// account) — takes it; one by another name doesn't, so a browser signed in
// as someone else never spends a colleague's invitation, and hears it is
// another person's. Nor does the one who wrote it. An account already a member
// of the workspace is let in again without spending it; a guest becomes a
// member, as any invitation to the workspace makes one. It joins in the role
// the invitation brings (acceptNameInvitation).

const nameInvitationOtherPerson = "nameInvitationOtherPerson"

func takeNameInvitationSignedIn(app core.App, user *core.Record, token string, now time.Time) (invitationTakeResponse, error) {
	// Used, withdrawn, past its days, its workspace going or member adds stopped: said as for a new account.
	if _, err := resolveSignupAdmission(app, token, "", now, serviceInvitationsAsked{}); err != nil {
		return invitationTakeResponse{}, err
	}
	invitation, err := loadWaitingNameInvitation(app, token, now)
	if errors.Is(err, errNameInvitationInvalid) {
		return invitationTakeResponse{}, nameInvitationEndedFor(app, token, now)
	}
	if err != nil {
		return invitationTakeResponse{}, err
	}
	if !invitedNameFits(invitation.Name, user.GetString("name")) {
		return invitationTakeResponse{}, invitationEnded{nameInvitationOtherPerson}
	}
	response := invitationTakeResponse{WorkspaceID: invitation.WorkspaceID}
	var role string
	err = app.DB().NewQuery(`SELECT [[role]] FROM {{leafen_workspace_memberships}}
		WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:user}`).
		Bind(dbx.Params{"workspace": invitation.WorkspaceID, "user": user.Id}).Row(&role)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return invitationTakeResponse{}, err
	}
	if role == workspaceRoleMember || role == workspaceRoleOwner {
		return response, nil
	}
	if user.Id == invitation.InviterID {
		return invitationTakeResponse{}, invitationEnded{nameInvitationOtherPerson}
	}
	return response, acceptNameInvitation(app, token, user, now.UTC())
}

// invitedNameFits is whether an account's name is the one an invitation by
// name was written for: every word of one among the other's, whatever their
// case, composition or the spaces around and between them.
func invitedNameFits(invited, account string) bool {
	words := func(name string) []string { return strings.Fields(strings.ToLower(norm.NFC.String(name))) }
	invitedWords, accountWords := words(invited), words(account)
	if len(invitedWords) == 0 || len(accountWords) == 0 {
		return false
	}
	if len(invitedWords) > len(accountWords) {
		invitedWords, accountWords = accountWords, invitedWords
	}
	left := map[string]int{}
	for _, word := range accountWords {
		left[word]++
	}
	for _, word := range invitedWords {
		if left[word] == 0 {
			return false
		}
		left[word]--
	}
	return true
}
