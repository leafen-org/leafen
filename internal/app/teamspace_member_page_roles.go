package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A teamspace's member may have a role of their own on its pages, higher
// than its members have, by "사용 권한 설정" on a member's row:
//   - it reaches every page that follows the teamspace's sharing, the higher
//     of the two winning (teamspaceMemberPageRole), and a member's role on the
//     teamspace's pages reads it there and nowhere else;
//   - none lower than the members' is given; choosing the members' own takes
//     it away, as do choosing "팀스페이스 멤버" again and being made an owner
//     — an owner has full access (teamspaceMemberStoredPageRole, and
//     upsertTeamspaceMember starting every member over);
//   - raising the members' role takes away those it passes, keeping one it
//     only meets (dropTeamspaceMemberPageRolesBelow);
//   - a page that leaves the teamspace's sharing — its owners' or members'
//     role changed there — keeps each one as that person's share on it, so
//     nothing changes for them there, and later changes don't reach it
//     (copyTeamspaceMemberPageRolesOnto).

// teamspaceMemberPageRole is the role a person's rows of a teamspace give
// them on its pages as one of its members: its members' role, or the higher
// one a row of theirs (their own or a group's) holds.
func teamspaceMemberPageRole(teamspace storedTeamspace, memberships []storedTeamspaceMember) string {
	role := teamspace.MemberPageRole
	for _, membership := range memberships {
		if membership.TeamspaceID == teamspace.ID && membership.Role == teamspaceMemberRoleMember &&
			pageShareRoleRank(membership.PageRole) > pageShareRoleRank(role) {
			role = membership.PageRole
		}
	}
	return role
}

// teamspaceMemberStoredPageRole is what a member change keeps as the
// member's own role on the teamspace's pages: an empty string unless update_member gives
// one above the members' role, which has to be a member's and no lower.
func teamspaceMemberStoredPageRole(teamspace storedTeamspace, input teamspaceMutationInput) (string, error) {
	switch {
	case input.PageRole == "":
		return "", nil
	case input.Action != teamspaceActionUpdateMember:
		return "", teamspaceRefused("pageRole is left out of %s: a member's own role on the teamspace's pages is given by update_member", input.Action)
	case !validTeamspacePageRole(input.PageRole):
		return "", teamspaceRefused("pageRole is %s, %s, %s or %s, not %q", teamspacePageRoleView, teamspacePageRoleComment,
			teamspacePageRoleEdit, teamspacePageRoleFullAccess, input.PageRole)
	case input.MemberRole != teamspaceMemberRoleMember:
		return "", teamspaceRefused("pageRole is left out for an owner: a teamspace's owners have full access to its pages")
	case pageShareRoleRank(input.PageRole) < pageShareRoleRank(teamspace.MemberPageRole):
		return "", teamspaceRefused("pageRole is %s or higher: no member has less on the teamspace's pages than its members' role",
			teamspace.MemberPageRole)
	case input.PageRole == teamspace.MemberPageRole:
		return "", nil
	}
	return input.PageRole, nil
}

// setTeamspaceMemberPageRole gives the member a change just wrote their own
// role on the teamspace's pages.
func setTeamspaceMemberPageRole(app core.App, member *teamspaceMemberWire, pageRole string) error {
	if member == nil || pageRole == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_teamspace_members}} SET [[page_role]]={:pageRole} WHERE [[id]]={:id} AND [[deleted_at]]=0
	`).Bind(dbx.Params{"pageRole": pageRole, "id": member.ID}).Execute()
	if err == nil {
		member.PageRole = pageRole
	}
	return err
}

// dropTeamspaceMemberPageRolesBelow takes away the members' own roles the
// teamspace's members' role now passes.
func dropTeamspaceMemberPageRolesBelow(app core.App, teamspaceID, memberRole string, now int64) error {
	ranks := []string{}
	for _, role := range []string{teamspacePageRoleView, teamspacePageRoleComment, teamspacePageRoleEdit} {
		if pageShareRoleRank(role) < pageShareRoleRank(memberRole) {
			ranks = append(ranks, role)
		}
	}
	if len(ranks) == 0 {
		return nil
	}
	params := dbx.Params{"teamspaceId": teamspaceID, "now": now}
	names := ""
	for index, role := range ranks {
		key := "role" + string(rune('a'+index))
		params[key] = role
		if index > 0 {
			names += ","
		}
		names += "{:" + key + "}"
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_teamspace_members}} SET [[page_role]]='',[[revision]]=[[revision]]+1,[[updated_at]]={:now}
		WHERE [[teamspace_id]]={:teamspaceId} AND [[deleted_at]]=0 AND [[page_role]] IN (` + names + `)
	`).Bind(params).Execute()
	return err
}

// copyTeamspaceMemberPageRolesOnto gives a page leaving its teamspace's
// sharing each member's own role on the teamspace's pages as their share
// on it, where they have no share as high already.
func copyTeamspaceMemberPageRolesOnto(app core.App, authorization pageAuthorization, teamspaceID string, now time.Time) error {
	workspaceID, pageID := authorization.Workspace.WorkspaceID, authorization.Page.Id
	members := []storedTeamspaceMember{}
	if err := app.DB().NewQuery(`
		SELECT [[principal_type]],[[principal_id]],[[page_role]] FROM {{leafen_teamspace_members}}
		WHERE [[teamspace_id]]={:teamspaceId} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0
			AND [[role]]='member' AND [[page_role]]!='' ORDER BY [[id]]
	`).Bind(dbx.Params{"teamspaceId": teamspaceID, "workspaceId": workspaceID}).All(&members); err != nil || len(members) == 0 {
		return err
	}
	own, err := loadPageShareRoles(app, workspaceID, []string{pageID}, "[[role]]")
	if err != nil {
		return err
	}
	owned := map[sharePrincipalKey]string{}
	for _, row := range own {
		owned[sharePrincipalKey{row.PrincipalType, row.PrincipalID}] = row.Role
	}
	for _, member := range members {
		if role, ok := owned[sharePrincipalKey{member.PrincipalType, member.PrincipalID}]; ok &&
			pageShareRoleRank(role) >= pageShareRoleRank(member.PageRole) {
			continue
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_page_permissions}}
				([[id]],[[workspace_id]],[[page_id]],[[principal_type]],[[principal_id]],[[role]],
				 [[created_by]],[[created_at]],[[updated_at]],[[invite_message]],[[notify_on_access]])
			VALUES ({:id},{:workspaceId},{:pageId},{:principalType},{:principalId},{:role},{:actorId},{:now},{:now},'',0)
			ON CONFLICT ([[page_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
				[[role]]=excluded.[[role]],[[updated_at]]=excluded.[[updated_at]],` + sharePageMakingKeptSQL("excluded.[[role]]") + `
		`).Bind(dbx.Params{
			"id": securityRandomID(), "workspaceId": workspaceID, "pageId": pageID,
			"principalType": member.PrincipalType, "principalId": member.PrincipalID, "role": member.PageRole,
			"actorId": authorization.Workspace.PrincipalID, "now": now.UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
