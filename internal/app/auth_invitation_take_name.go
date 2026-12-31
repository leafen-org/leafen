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
// another person's. Nor does the one who wrote it, nor one taken out of
// the workspace since it was written (workspace_taken_out.go). An account already a member
// of the workspace is let in again without spending it; a guest becomes a
// member, as any invitation to the workspace makes one. It joins in the role
// the invitation brings (acceptNameInvitation). One already used opens the
// workspace still for the member who joined by it, and no one else
// (nameInvitationJoinedBy): without an email, the link in a chat is their way
// back (2026-12-29: they were told it had been used and to ask for a new one).

const nameInvitationOtherPerson = "nameInvitationOtherPerson"

func takeNameInvitationSignedIn(app core.App, user *core.Record, token string, now time.Time) (invitationTakeResponse, error) {
	// Used, withdrawn, past its days, its workspace going or member adds stopped: said as for a new account.
	if _, err := resolveSignupAdmission(app, token, "", now, serviceInvitationsAsked{}); errors.Is(err, errSignupInvitationInvalid) {
		workspaceID, joinErr := nameInvitationJoinedBy(app, user.Id, token)
		if joinErr != nil {
			return invitationTakeResponse{}, joinErr
		}
		if workspaceID == "" {
			return invitationTakeResponse{}, err
		}
		return invitationTakeResponse{WorkspaceID: workspaceID}, nil
	} else if err != nil {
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
	if out, err := takenOutOfWorkspaceSince(app, invitation.WorkspaceID, user.Id, invitation.CreatedAt); err != nil {
		return invitationTakeResponse{}, err
	} else if out {
		return invitationTakeResponse{}, invitationEnded{nameInvitationTakenOut}
	}
	if user.Id == invitation.InviterID {
		return invitationTakeResponse{}, invitationEnded{nameInvitationOtherPerson}
	}
	return response, acceptNameInvitation(app, token, user, now.UTC())
}

// nameInvitationJoinedBy is the workspace the invitation by name let the
// account into, while it is a member there; "" for anyone else, or where the
// workspace is being deleted.
func nameInvitationJoinedBy(app core.App, userID, token string) (string, error) {
	workspaceID := ""
	err := app.DB().NewQuery(`SELECT [[invitation]].[[workspace_id]] FROM {{leafen_workspace_name_invitations}} [[invitation]]
		JOIN {{leafen_workspace_memberships}} [[membership]] ON [[membership]].[[workspace_id]] = [[invitation]].[[workspace_id]]
			AND [[membership]].[[user_id]] = [[invitation]].[[joined_user_id]] AND [[membership]].[[role]] IN ({:member}, {:owner})
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[invitation]].[[workspace_id]] AND [[workspace]].[[deletion_job_id]] = ''
		WHERE [[invitation]].[[token_hash]] = {:hash} AND [[invitation]].[[status]] = 'joined' AND [[invitation]].[[joined_user_id]] = {:user}`).
		Bind(dbx.Params{
			"hash": invitationCodeHash(strings.TrimSpace(token)), "user": userID,
			"member": workspaceRoleMember, "owner": workspaceRoleOwner,
		}).Row(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return workspaceID, err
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
