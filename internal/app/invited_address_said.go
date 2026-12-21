package app

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An email invitation's copied link opened by someone whose address another
// account only says is its own — added where no mail could confirm it, signed
// up with where nothing asked, or given by another workspace's copied link.
// Most often the two are one person: on a server that sends no mail every
// address is unproven, and someone with an account here opens another
// workspace's invitation where they aren't logged in. So they are told that an
// account uses the address, to log in to it if it is theirs; made another
// account without a word, they would have two. But an address is someone's
// once proven (account_email_proof.go), so that account keeps no one out:
// whoever says it isn't theirs (withoutEmail) comes in. The link proves the
// address no more than that account did, so it isn't taken off it: anyone
// handed a copied link could take the address another person logs in with, and
// the account would learn from its own list of addresses that someone was
// invited. The one who came by the link has an account
// without the address, as an invitation by name makes one, and gets what that
// one invitation gives, by their account: the workspace's membership, or the
// page's share, which names their account from then on. The other account
// keeps its address and hears of nothing, and the address stays to whoever
// proves it. A service's own invitation needs nothing more: its service is
// told who came (tellServiceArrival).

// invitedAddressSaid is the cause (api_error_because.go) an invitation is
// refused for where another account only says the address is its own: the
// screen asks its person whether that account is theirs.
const invitedAddressSaid = "invitedAddressSaid"

// errInvitedAddressSaid is that refusal, one of an address that has an
// account already.
var errInvitedAddressSaid = fmt.Errorf("%w: the address is one the account only says is its own", errRegistrationAccountExists)

// invitedAddressSaidMessage is what it says, to whoever calls without a screen.
const invitedAddressSaidMessage = "An account here already uses this invitation's email: log in to it to accept the invitation if it's yours. " +
	"If it isn't, send withoutEmail: true to come in with an account that has no email yet."

// takeInvitationWithoutAddress gives the account what the email invitation a
// code opens gives, without the address it was sent to.
func takeInvitationWithoutAddress(app core.App, userID, token string, now time.Time) error {
	if !strings.HasPrefix(token, signupInvitationTokenPrefix) {
		return nil
	}
	stored := takenInvitation{}
	if err := app.DB().NewQuery(`SELECT [[kind]], [[email]], [[source_id]] FROM {{leafen_signup_invitations}} WHERE [[token_hash]] = {:hash}`).
		Bind(dbx.Params{"hash": invitationCodeHash(token)}).One(&stored); err != nil {
		return err
	}
	if stored.Kind == signupInvitationPage {
		return takePageShareWithoutAddress(app, userID, stored.SourceID, now)
	}
	// With no address to be let in by later, an account is made only where it
	// joins now, as by an invitation by name.
	if err := memberAddsStoppedOr(app, nil); err != nil {
		return err
	}
	invitation := pendingWorkspaceInvitation{}
	err := app.DB().NewQuery(`SELECT ` + pendingWorkspaceInvitationColumns + `
		WHERE [[invitation]].[[id]] = {:id} AND [[invitation]].[[status]] = 'pending' AND [[workspace]].[[deletion_job_id]] = ''`).
		Bind(dbx.Params{"id": stored.SourceID}).One(&invitation)
	if errors.Is(err, sql.ErrNoRows) {
		return errSignupInvitationInvalid
	}
	if err != nil {
		return err
	}
	return joinByWorkspaceInvitation(app, invitation, userID)
}

// takePageShareWithoutAddress makes a page's share with an address the
// account's own, the same share under their account, and lets them into the
// workspace's organization as a guest. Where the page is shared with the
// account already, that share stays the one it has, with the wider role.
func takePageShareWithoutAddress(app core.App, userID, shareID string, now time.Time) error {
	share := struct {
		WorkspaceID    string `db:"workspace_id"`
		PageID         string `db:"page_id"`
		Role           string `db:"role"`
		CreatedBy      string `db:"created_by"`
		Message        string `db:"invite_message"`
		OrganizationID string `db:"organization"`
	}{}
	err := app.DB().NewQuery(`SELECT [[share]].[[workspace_id]], [[share]].[[page_id]], [[share]].[[role]], [[share]].[[created_by]],
			[[share]].[[invite_message]], [[workspace]].[[organization]]
		FROM {{leafen_page_permissions}} [[share]] JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[share]].[[workspace_id]]
		WHERE [[share]].[[id]] = {:id} AND [[share]].[[principal_type]] = 'email' AND [[workspace]].[[deletion_job_id]] = ''`).
		Bind(dbx.Params{"id": shareID}).One(&share)
	if errors.Is(err, sql.ErrNoRows) {
		return errSignupInvitationInvalid
	}
	if err != nil {
		return err
	}
	// An organization that keeps guests or outside addresses out lets no one
	// in by it, and the link stays unused for when it does.
	options, err := sharingSecurityShareOptions(app, share.OrganizationID)
	if err != nil {
		return err
	}
	if !options.Guests || !options.ExternalEmail {
		return errSignupInvitationInvalid
	}
	if err := admitOrganizationGuest(app, share.OrganizationID, share.CreatedBy, userID); err != nil {
		return err
	}
	had := ""
	err = app.DB().NewQuery(`SELECT [[role]] FROM {{leafen_page_permissions}}
		WHERE [[page_id]] = {:page} AND [[principal_type]] = 'user' AND [[principal_id]] = {:user}`).
		Bind(dbx.Params{"page": share.PageID, "user": userID}).Row(&had)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if had != "" {
		role := had
		if pageShareRoleRank(share.Role) > pageShareRoleRank(had) {
			role = share.Role
		}
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_page_permissions}}
			WHERE [[page_id]] = {:page} AND [[principal_type]] = 'user' AND [[principal_id]] = {:user}`).
			Bind(dbx.Params{"page": share.PageID, "user": userID}).Execute(); err != nil {
			return err
		}
		share.Role = role
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_page_permissions}}
		SET [[principal_type]] = 'user', [[principal_id]] = {:user}, [[role]] = {:role}, [[updated_at]] = MAX([[created_at]], {:now})
		WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": shareID, "user": userID, "role": share.Role, "now": now.UnixMilli()}).Execute(); err != nil {
		return err
	}
	// Its line in the updates of whoever shared it was written then (inviteAddressToPage).
	return tellPageShareInvite(app, share.WorkspaceID, share.PageID, share.CreatedBy, userID, shareID, now, share.Message, true)
}

// pageShareTakenBy is where a page's email invitation that became this
// account's own share leads, opened again: its page, or nothing where the
// share isn't theirs.
func pageShareTakenBy(app core.App, userID string, stored takenInvitation) (invitationTakeResponse, error) {
	response := invitationTakeResponse{}
	if stored.Kind != signupInvitationPage {
		return response, nil
	}
	err := app.DB().NewQuery(`SELECT [[workspace_id]], [[page_id]] FROM {{leafen_page_permissions}}
		WHERE [[id]] = {:id} AND [[principal_type]] = 'user' AND [[principal_id]] = {:user}`).
		Bind(dbx.Params{"id": stored.SourceID, "user": userID}).Row(&response.WorkspaceID, &response.PageID)
	if errors.Is(err, sql.ErrNoRows) {
		return invitationTakeResponse{}, nil
	}
	return response, err
}
