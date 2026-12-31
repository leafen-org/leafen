package app

import (
	"cmp"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page at its teamspace's top takes its sharing from the teamspace's
// default: its owners and members have the teamspace's roles on it. Changing
// either group's role there unlinks the page from that default, a database's
// at the top too: the change asks first whether to change the access and
// unlink the page's sharing, then the share window notes over its people
// that the page's sharing is no longer linked to the teamspace's default,
// and its "설정 복원" asks to give the groups the teamspace's roles again.
// The page holds the roles it was given (page_teamspace_roles.go): while it
// does, it is unlinked.

// pageAtTeamspaceTop says whether a teamspace's page stands at its top, no
// page above it — not a page unlinked from the page above it, which holds
// its own sharing too.
func pageAtTeamspaceTop(app core.App, workspaceID string, page *core.Record) (bool, error) {
	if page.GetString("teamspace_id") == "" {
		return false, nil
	}
	ids, err := loadPageAccessAncestorIDs(app, workspaceID, page.Id)
	if err != nil || len(ids) > 1 {
		return false, err
	}
	unlinked, err := pageShareUnlinked(app, page.Id)
	return !unlinked, err
}

// pageOwnTeamspaceRoles reads the roles a page holds of its own, and whether
// it holds any.
func pageOwnTeamspaceRoles(app core.App, workspaceID, teamspaceID, pageID string) (storedPageTeamspaceRoles, bool, error) {
	roles := storedPageTeamspaceRoles{}
	err := app.DB().NewQuery(`
		SELECT [[page_id]],[[owner_role]],[[member_role]],[[open_role]] FROM {{leafen_page_teamspace_roles}}
		WHERE [[page_id]]={:pageId} AND [[workspace_id]]={:workspaceId} AND [[teamspace_id]]={:teamspaceId}
	`).Bind(dbx.Params{"pageId": pageID, "workspaceId": workspaceID, "teamspaceId": teamspaceID}).One(&roles)
	if errors.Is(err, sql.ErrNoRows) {
		return roles, false, nil
	}
	return roles, err == nil, err
}

// pageTeamspaceDefaultUnlinked says whether a page at its teamspace's top no
// longer follows the teamspace's default: it holds roles of its own.
func pageTeamspaceDefaultUnlinked(app core.App, workspaceID string, page *core.Record) (bool, error) {
	top, err := pageAtTeamspaceTop(app, workspaceID, page)
	if err != nil || !top {
		return false, err
	}
	_, own, err := pageOwnTeamspaceRoles(app, workspaceID, page.GetString("teamspace_id"), page.Id)
	if err != nil || own {
		return own, err
	}
	everyone, err := pageEveryoneShareOverTeamspace(app, workspaceID, page)
	return everyone != "", err
}

// pageEveryoneShareOverTeamspace is the role a page at its teamspace's top
// gives everyone in the workspace by a share of its own, where that is not
// what the open teamspace gives them; "" for a page that leaves them at the
// teamspace's. A closed teamspace gives them nothing here to differ from.
func pageEveryoneShareOverTeamspace(app core.App, workspaceID string, page *core.Record) (string, error) {
	teamspace := storedTeamspace{}
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[access]],[[open_page_role]],[[outside_access]] FROM {{leafen_teamspaces}}
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0`).
		Bind(dbx.Params{"id": page.GetString("teamspace_id"), "workspaceId": workspaceID}),
		&teamspace.Access, &teamspace.OpenPageRole, &teamspace.OutsideAccess); err != nil || !found {
		return "", err
	}
	outside, role := teamspaceOutsideRole(teamspace), ""
	if outside == teamspacePageRoleNone {
		return "", nil
	}
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[role]] FROM {{leafen_page_permissions}}
		WHERE [[page_id]]={:pageId} AND [[workspace_id]]={:workspaceId} AND [[principal_type]]={:type} AND [[principal_id]]={:workspaceId}`).
		Bind(dbx.Params{"pageId": page.Id, "workspaceId": workspaceID, "type": publicMutationPrincipalWorkspace}), &role); err != nil {
		return "", err
	}
	if pageAccessRoleFromTeamspaceRole(role) <= pageAccessRoleFromTeamspaceRole(outside) {
		return "", nil
	}
	return role, nil
}

// populatePublicMutationTeamspaceUnlink says which teamspace's default a page
// at its top left, and what linking it again changes: its owners and
// members get the teamspace's roles. It reports whether the page is one.
func populatePublicMutationTeamspaceUnlink(app core.App, authorization pageAuthorization, state *publicMutationState) (bool, error) {
	unlinked, err := pageTeamspaceDefaultUnlinked(app, state.WorkspaceID, authorization.Page)
	if err != nil || !unlinked {
		return false, err
	}
	teamspaceID := authorization.Page.GetString("teamspace_id")
	_, teamspace, _, err := authorizePageTeamspace(app, authorization.Workspace.PrincipalID, state.WorkspaceID, teamspaceID)
	if errors.Is(err, errTeamspaceNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	roles, own, err := pageOwnTeamspaceRoles(app, state.WorkspaceID, teamspaceID, authorization.Page.Id)
	if err != nil {
		return false, err
	}
	everyone, err := pageEveryoneShareOverTeamspace(app, state.WorkspaceID, authorization.Page)
	if err != nil {
		return false, err
	}
	changes := []publicMutationTeamspaceRelinkChange{}
	if own && roles.OwnerRole != teamspacePageRoleFullAccess {
		changes = append(changes, publicMutationTeamspaceRelinkChange{
			Group: pageTeamspaceGroupOwner, FromRole: roles.OwnerRole, ToRole: teamspacePageRoleFullAccess,
		})
	}
	if own && roles.MemberRole != teamspace.MemberPageRole {
		changes = append(changes, publicMutationTeamspaceRelinkChange{
			Group: pageTeamspaceGroupMember, FromRole: roles.MemberRole, ToRole: teamspace.MemberPageRole,
		})
	}
	if outside := teamspaceOutsideRole(teamspace); everyone != "" || roles.OpenRole != "" && roles.OpenRole != outside {
		changes = append(changes, publicMutationTeamspaceRelinkChange{
			Group: pageTeamspaceGroupEveryone, FromRole: cmp.Or(everyone, roles.OpenRole), ToRole: outside,
		})
	}
	state.ShareUnlink = &publicMutationShareUnlink{
		ParentID: teamspace.ID, ParentTitle: teamspace.Name, Teamspace: true,
		Changes: []publicMutationRelinkChange{}, TeamspaceChanges: changes,
	}
	return true, nil
}

// relinkPageTeamspaceDefault gives a page at its teamspace's top unlinked
// from the teamspace's default the teamspace's roles again, reporting
// whether it was one. What it gave everyone in the workspace over the
// teamspace's goes with its own roles.
func relinkPageTeamspaceDefault(app core.App, authorization pageAuthorization) (bool, error) {
	workspaceID := authorization.Workspace.WorkspaceID
	unlinked, err := pageTeamspaceDefaultUnlinked(app, workspaceID, authorization.Page)
	if err != nil || !unlinked {
		return false, err
	}
	if everyone, err := pageEveryoneShareOverTeamspace(app, workspaceID, authorization.Page); err != nil {
		return true, err
	} else if everyone != "" {
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_page_permissions}}
			WHERE [[page_id]]={:pageId} AND [[workspace_id]]={:workspaceId} AND [[principal_type]]={:type} AND [[principal_id]]={:workspaceId}`).
			Bind(dbx.Params{"pageId": authorization.Page.Id, "workspaceId": workspaceID, "type": publicMutationPrincipalWorkspace}).Execute(); err != nil {
			return true, err
		}
	}
	return true, deletePageTeamspaceRoles(app, workspaceID, authorization.Page.Id)
}
