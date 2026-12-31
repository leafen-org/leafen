package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// populatePublicMutationOwnPermissions lists a window of the page's own
// shares, after the read's cursor, as its share window's rows: not the
// workspace's, which its general access says, nor one no wider than what a
// page above gives the same one (ownShareCoveredSQL), which the window lists
// under that page. A read of one person's or address's lines (read.Of) lists
// theirs alone, by whichever name the page has them: a share given to one by
// another name changes the one they have (storedSharePrincipal).
func populatePublicMutationOwnPermissions(
	ctx context.Context, app core.App, authorization pageAuthorization, state *publicMutationState, read shareWindowRead,
) error {
	cursor, err := decodePublicMutationPermissionCursor(
		read.Permission, authorization.Workspace.PrincipalID, state.WorkspaceID, state.PageID, "", state.Revision,
	)
	if err != nil {
		return err
	}
	// An address is compared as a share's address is (storedSharePrincipal):
	// one kept before addresses were lowered is still theirs.
	index, of, person, address := "INDEXED BY [[idx_leafen_page_permissions_roster]]", "", "", ""
	if read.Of.Type != "" {
		if person, err = sharedPerson(app, state.WorkspaceID, read.Of.Type, read.Of.ID); err != nil {
			return err
		}
		if read.Of.Type == publicMutationPrincipalEmail {
			address = read.Of.ID
		}
		index = ""
		of = ` AND [[permission]].[[id]] IN (
			SELECT [[id]] FROM {{leafen_page_permissions}} INDEXED BY [[idx_leafen_page_permissions_page_principal]]
			WHERE [[page_id]]={:pageId} AND [[principal_type]]='user' AND [[principal_id]]={:ofPerson}
			UNION ALL SELECT [[id]] FROM {{leafen_page_permissions}}
			WHERE [[page_id]]={:pageId} AND [[principal_type]]='email' AND lower(trim([[principal_id]]))={:ofAddress}
			UNION ALL SELECT [[share]].[[id]] FROM {{leafen_page_permissions}} [[share]]
			WHERE [[share]].[[page_id]]={:pageId} AND [[share]].[[principal_type]]='email' AND ` + accountShareEmailSQL("[[share]]", "ofPerson") + `)`
	}
	above, err := publicMutationSharesAbove(app, state.WorkspaceID, state.PageID)
	if err != nil {
		return err
	}
	database, err := loadDatabaseAbove(app, authorization.Page)
	if err != nil {
		return err
	}
	permissions := []storedPublicMutationPermission{}
	err = app.DB().NewQuery(`
		SELECT [[permission]].[[id]],[[permission]].[[principal_type]],[[permission]].[[principal_id]],
			` + publicMutationPrincipalColumnsSQL + `,
			[[permission]].[[role]],[[permission]].[[makes_pages]],[[permission]].[[created_at]],
			COALESCE((SELECT [[pageRule]].[[property_id]] FROM {{leafen_database_page_rules}} [[pageRule]]
				WHERE [[pageRule]].[[id]]=[[permission]].[[rule_id]]), '') AS [[rule_property_id]],
			COALESCE((SELECT [[ruleProperty]].[[name]] FROM {{leafen_database_page_rules}} [[pageRule]]
				JOIN {{leafen_database_properties}} [[ruleProperty]] ON [[ruleProperty]].[[id]]=[[pageRule]].[[property_id]]
				WHERE [[pageRule]].[[id]]=[[permission]].[[rule_id]]), '') AS [[rule]],
			EXISTS (SELECT 1 FROM {{leafen_database_page_rules}} [[creatorRule]]
				WHERE [[creatorRule]].[[id]]=[[permission]].[[rule_id]] AND [[creatorRule]].[[property_id]]='created_by') AS [[rule_creator]],
			CASE WHEN [[permission]].[[principal_type]]='email' AND [[invited]].[[id]] IS NULL THEN COALESCE((SELECT [[signup]].[[token_cipher]]
				FROM {{leafen_signup_invitations}} [[signup]]
				WHERE [[signup]].[[kind]]='page' AND [[signup]].[[source_id]]=[[permission]].[[id]]), '') ELSE '' END AS [[signup_seal]],
			CASE WHEN [[permission]].[[principal_type]]='email' AND [[invited]].[[id]] IS NULL THEN COALESCE((SELECT CASE
				WHEN ` + inviteMailWaitingSQL("status", "error_code") + ` THEN 'waiting'
				WHEN [[mail]].[[error_code]]='rate_limited' THEN 'limited'
				WHEN ` + pageInviteMailFailedSQL("mail.status", "mail.error_code") + ` THEN 'failed' ELSE '' END
				FROM {{leafen_page_invite_emails}} [[mail]] WHERE [[mail]].[[share_id]]=[[permission]].[[id]]), '') ELSE '' END AS [[invite_mail]],
			COALESCE((SELECT [[next_attempt_at]] FROM {{leafen_page_invite_emails}}
				WHERE [[share_id]]=[[permission]].[[id]] AND [[invited]].[[id]] IS NULL AND ` + inviteMailWaitingSQL("status", "error_code") + `), 0) AS [[mail_waits_until]]
		FROM {{leafen_page_permissions}} [[permission]] ` + index + `
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[page_id]]={:pageId}` + of + `
			AND [[permission]].[[principal_type]]!='workspace' AND NOT ` + ownShareCoveredSQL("[[permission]]") + `
			AND ({:afterId}='' OR [[permission]].[[created_at]]>{:afterCreated}
				OR ([[permission]].[[created_at]]={:afterCreated} AND [[permission]].[[id]]>{:afterId}))
		ORDER BY [[permission]].[[created_at]],[[permission]].[[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(database.bind(dbx.Params{
		"workspaceId": state.WorkspaceID, "pageId": state.PageID, "pages": above, "ownerId": state.AccessOwner.PrincipalID,
		"afterCreated": cursor.CreatedAt, "afterId": cursor.ID, "ofPerson": person, "ofAddress": address,
		"limit": publicMutationPermissionWindow + 1,
	})).All(&permissions)
	if err != nil {
		return err
	}
	hasMore := len(permissions) > publicMutationPermissionWindow
	if hasMore {
		permissions = permissions[:publicMutationPermissionWindow]
	}
	sight := newDatabaseValueSight(app, authorization.Workspace.PrincipalID)
	for _, permission := range permissions {
		// A rule by a property that shows the reader nothing is told without its name.
		closed := false
		if permission.Rule != "" {
			shown, err := sight.property(permission.RulePropertyID)
			if err != nil {
				return err
			}
			if closed = !shown.Named; closed {
				permission.Rule = ""
			}
		}
		// Kept sealed (invitation_codes_at_rest.go).
		signupToken, err := openInvitationCode(app, permission.SignupSeal)
		if err != nil {
			return err
		}
		state.Permissions = append(state.Permissions, publicMutationPermission{
			ID: permission.ID, PrincipalType: permission.PrincipalType,
			PrincipalID: permission.PrincipalID, PrincipalLabel: permission.PrincipalLabel,
			PrincipalEmail: permission.PrincipalEmail, PrincipalUserID: permission.PrincipalUser, Role: permission.Role,
			CreatePages: permission.MakesPages && sharePageMakingRole(permission.Role), Guest: permission.Guest, Restricted: permission.Restricted,
			Rule: permission.Rule, RuleCreator: permission.RuleCreator, RuleClosed: closed, SignupToken: signupToken,
			InviteMail: permission.InviteMail, MailWaitsUntil: permission.MailWaitsUntil,
		})
	}
	if hasMore {
		last := permissions[len(permissions)-1]
		next, err := encodePublicMutationPermissionCursor(publicMutationPermissionCursor{
			Version:     publicMutationPermissionCursorVersion,
			PrincipalID: authorization.Workspace.PrincipalID,
			WorkspaceID: state.WorkspaceID, PageID: state.PageID, Revision: state.Revision,
			CreatedAt: last.CreatedAt, ID: last.ID,
		})
		if err != nil {
			return err
		}
		state.PermissionsNextCursor = &next
	}
	return nil
}
