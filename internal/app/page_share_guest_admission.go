package app

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone outside an organization a page of which is shared with them by
// email comes into it as a guest: at once when the address
// belongs to an account that verified it, or when an account verifies it
// later. A guest opens only the pages shared with them. An organization
// whose sharing security settings keep out guests or emails outside it
// admits no one, and someone already in it — deactivated or not — stays as
// they are.

// emailAdmissionWindow is how many organizations, or invitations, one read
// looks at when a verified address is let in; the rest are read after it, to
// the last (2026-11-23: the first hundred read and then those whose settings
// keep the address out left out, the hundred-and-first was never let in).
const emailAdmissionWindow = 100

// admitEmailShareGuest lets the account whose address a page of the
// workspace is shared with (pageShareEmailAccount) into the organization as
// a guest when it isn't in it yet. The share was admitted under the
// organization's settings as it was made.
func admitEmailShareGuest(app core.App, organizationID, workspaceID, actorID, email string) error {
	account, err := pageShareEmailAccount(app, workspaceID, email)
	if err != nil || account == "" {
		// No one has verified the address yet.
		return err
	}
	return admitOrganizationGuest(app, organizationID, actorID, account)
}

// admitPendingEmailShareGuests lets an account that has verified its email
// into each organization that shares a page with that email where the
// email counts (account_email_workspace_trust.go) and that still allows
// guests and emails outside it.
func admitPendingEmailShareGuests(app core.App, user *core.Record) error {
	if user == nil {
		return nil
	}
	after := ""
	for {
		organizations := []string{}
		if err := app.DB().NewQuery(`
			SELECT DISTINCT [[workspace]].[[organization]]
			FROM {{leafen_page_permissions}} [[permission]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[permission]].[[workspace_id]]
			WHERE [[permission]].[[principal_type]] = 'email'
				AND ` + accountShareEmailSQL("[[permission]]", "userId") + `
				AND [[workspace]].[[organization]] != '' AND [[workspace]].[[deletion_job_id]] = ''
				AND [[workspace]].[[organization]] > {:after}
			ORDER BY [[workspace]].[[organization]] LIMIT {:limit}
		`).Bind(dbx.Params{"userId": user.Id, "after": after, "limit": emailAdmissionWindow}).Column(&organizations); err != nil {
			return err
		}
		for _, organizationID := range organizations {
			options, err := sharingSecurityShareOptions(app, organizationID)
			if err != nil {
				return err
			}
			if !options.Guests || !options.ExternalEmail {
				continue
			}
			if err := admitOrganizationGuest(app, organizationID, user.Id, user.Id); err != nil {
				return err
			}
		}
		if len(organizations) < emailAdmissionWindow {
			return nil
		}
		after = organizations[len(organizations)-1]
	}
}

func admitOrganizationGuest(app core.App, organizationID, actorID, userID string) error {
	return admitOrganizationGuestVia(app, organizationID, actorID, userID, "page_share_email")
}

// admitOrganizationGuestVia is admitOrganizationGuest saying in the audit log
// what let them in: a page shared by email, or a guest invite link.
func admitOrganizationGuestVia(app core.App, organizationID, actorID, userID, via string) error {
	var memberships int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_organization_memberships}}
		WHERE [[organization]]={:organizationId} AND [[user]]={:userId}
	`).Bind(dbx.Params{"organizationId": organizationID, "userId": userID}).Row(&memberships); err != nil {
		return err
	}
	if memberships > 0 {
		return nil
	}
	if _, err := app.FindRecordById(organizationsCollection, organizationID); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if err := ensureOrganizationMembership(
		app, organizationID, userID, organizationRoleGuest, organizationMemberStatusActive,
	); err != nil {
		return err
	}
	return recordOrganizationAuditEvent(app, organizationAuditEvent{
		OrganizationID: organizationID, ActorID: actorID,
		Action: "organization_member.guest_admit", TargetType: "user", TargetID: userID,
		Metadata: map[string]any{"via": via}, OccurredAt: time.Now().UTC().UnixMilli(),
	})
}

// pageShareAccountAdmittedVia is what the audit log says let a guest in when
// a page was shared with their account by name.
const pageShareAccountAdmittedVia = "page_share_account"

// admitAccountShareGuest takes a page's share with an account: someone of
// the workspace's organization, or someone the sharer works with in another
// workspace on this server (accountColleaguesSQL) — or an account the server
// named by its ID (withSharedAccount: the person who asked for it, someone in
// a conversation with the sharer, someone the sharer finds among the server's
// people) —, whom the share brings into the
// organization as a guest, as a share by email does — found by name in the
// share box, with or without an address (2026-12-02: an account made by a
// name invitation could be shared with only through a new link). The
// organization's and the teamspace's sharing settings were checked first
// (enforceSharingSecurityShare). Anyone else, and someone the organization
// already holds without being active in it, is refused.
func admitAccountShareGuest(ctx context.Context, app core.App, authorization pageAuthorization, userID string) error {
	comes, err := accountShareBringsGuest(ctx, app, authorization, userID)
	if err != nil || !comes {
		return err
	}
	return admitOrganizationGuestVia(app, authorization.Workspace.Organization.OrganizationID, authorization.Workspace.PrincipalID, userID,
		pageShareAccountAdmittedVia)
}

// accountShareBringsGuest is that rule, changing nothing: whether the share
// brings the account in as a guest, false for one the organization holds, or
// why the account can't be shared with. A guest asked for of an owner goes by
// it too (requestGuestInvite), as whoever asks shares with them.
func accountShareBringsGuest(ctx context.Context, app core.App, authorization pageAuthorization, userID string) (bool, error) {
	organizationID := authorization.Workspace.Organization.OrganizationID
	refused := publicMutationRefused("principalId names no person of this workspace's organization or of your other workspaces on this server, nor anyone you find on it; share by email to invite someone new")
	if _, err := authorizeOrganization(app, userID, organizationID, permissionOrganizationActive); err == nil {
		return false, nil
	} else if !isPermissionDenied(err) {
		return false, refusedUnlessStorage(refused, err)
	}
	colleagues := "AND [[user]].[[id]] IN (" + accountColleaguesSQL(app, "{:actor}") + ")"
	if sharedAccount(ctx, userID) {
		colleagues = ""
	}
	var colleague bool
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{users}} [[user]]
		WHERE [[user]].[[id]] = {:user} AND [[user]].[[id]] != {:actor} ` + colleagues + `
			AND NOT EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[held]]
				WHERE [[held]].[[organization]] = {:organization} AND [[held]].[[user]] = [[user]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[app_account]] WHERE [[app_account]].[[user_id]] = [[user]].[[id]])
			AND EXISTS (SELECT 1 FROM {{leafen_administrator_account_states}} [[account]]
				WHERE [[account]].[[user_id]] = [[user]].[[id]] AND [[account]].[[status]] = {:active}))`).Bind(dbx.Params{
		"user": userID, "actor": authorization.Workspace.PrincipalID, "organization": organizationID,
		"active": administratorAccountStatusActive,
	}).Row(&colleague); err != nil {
		return false, err
	}
	if !colleague {
		return false, refused
	}
	return true, nil
}
