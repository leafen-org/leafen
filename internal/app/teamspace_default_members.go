package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// teamspaceDefaultMemberIDPrefix marks a members-list row standing for
// someone who is in a default teamspace as everyone in the workspace is,
// without a row of their own: "default:" and their account. It never names a
// stored row (those are 15 letters and digits), and it sorts with them by id.
const teamspaceDefaultMemberIDPrefix = "default:"

// teamspaceDefaultPeopleSQL lists, as user_id, everyone a default teamspace
// of the workspace ({:workspaceId}) holds as everyone in it: its owner and
// its members other than restricted ones — the people teamspaceEffectiveMembersSQL
// counts in each of its default teamspaces — apps' accounts left out, as the
// count leaves them out.
func teamspaceDefaultPeopleSQL() string {
	return `
		SELECT [[person]].[[user_id]] FROM (
			SELECT [[workspace]].[[workspace_owner]] AS [[user_id]]
			FROM {{leafen_workspaces}} [[workspace]] WHERE [[workspace]].[[id]]={:workspaceId}
			UNION
			SELECT [[membership]].[[user_id]] FROM {{leafen_workspace_memberships}} [[membership]]
			WHERE [[membership]].[[workspace_id]]={:workspaceId}
				AND NOT ` + workspaceRestrictedMemberSQL("[[membership]].[[workspace_id]]", "[[membership]].[[user_id]]") + `
		) [[person]]
		WHERE [[person]].[[user_id]]!='' AND NOT ` + integrationAccountSQL("[[person]].[[user_id]]")
}

// readTeamspaceMemberWindow is a window of a teamspace's members list, by id
// after afterID. A default teamspace lists everyone in it, in its 멤버 tab
// and its count: those with a row of their
// own (an owner, a group) as stored, and everyone else the workspace puts in
// it as a member (teamspaceDefaultMemberIDPrefix), so the list, its head's
// count and the teamspaces list's "N members" name the same people.
func readTeamspaceMemberWindow(
	ctx context.Context, app core.App, workspaceID, teamspaceID string, isDefault bool, afterID string, limit int,
) ([]storedTeamspaceMember, error) {
	stored := `
		SELECT [[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],
			[[workspace_member_id]],[[role]],[[page_role]],[[revision]],[[created_by]],[[created_at]],[[updated_at]]
		FROM {{leafen_teamspace_members}} WHERE [[workspace_id]]={:workspaceId}
			AND [[teamspace_id]]={:teamspaceId} AND [[deleted_at]]=0`
	query := stored + ` AND [[id]]>{:afterId} ORDER BY [[id]] LIMIT {:limit}`
	if isDefault {
		query = `SELECT * FROM (` + stored + `
			UNION ALL
			SELECT '` + teamspaceDefaultMemberIDPrefix + `' || [[default_person]].[[user_id]],{:workspaceId},{:teamspaceId},'user',
				[[default_person]].[[user_id]],[[default_person]].[[user_id]],'` + teamspaceMemberRoleMember + `','',0,'',0,0
			FROM (` + teamspaceDefaultPeopleSQL() + `) [[default_person]]
			WHERE NOT EXISTS (SELECT 1 FROM {{leafen_teamspace_members}} [[own_row]]
				WHERE [[own_row]].[[teamspace_id]]={:teamspaceId} AND [[own_row]].[[deleted_at]]=0
					AND [[own_row]].[[principal_type]]='user' AND [[own_row]].[[principal_id]]=[[default_person]].[[user_id]])
		) WHERE [[id]]>{:afterId} ORDER BY [[id]] LIMIT {:limit}`
	}
	members := []storedTeamspaceMember{}
	err := app.DB().NewQuery(query).WithContext(ctx).Bind(dbx.Params{
		"workspaceId": workspaceID, "teamspaceId": teamspaceID, "afterId": afterID, "limit": limit,
	}).All(&members)
	return members, err
}

// teamspaceUpdateNonMemberRefusal is why a role can't be given to someone
// without a row in the teamspace (lookup, the read of their row): they aren't
// in it — unless it is a default teamspace that holds them as everyone in the
// workspace, where the role is theirs to be given, as on any member's row
// (readTeamspaceMemberWindow lists them). Nil lets the change go on.
func teamspaceUpdateNonMemberRefusal(
	app core.App, authority teamspaceAuthority, teamspace storedTeamspace, input teamspaceMutationInput, lookup error,
) error {
	if input.Action != teamspaceActionUpdateMember || !errors.Is(lookup, sql.ErrNoRows) {
		return nil
	}
	settings, err := loadTeamspaceSettings(app, authority)
	if err != nil {
		return err
	}
	if input.PrincipalType != "user" || !settings.isDefault(teamspace.ID) {
		return errTeamspaceNotMember
	}
	held := false
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM (` + teamspaceDefaultPeopleSQL() + `) [[default_person]]
		WHERE [[default_person]].[[user_id]]={:userId})`).
		Bind(dbx.Params{"workspaceId": authority.Workspace.WorkspaceID, "userId": input.PrincipalID}).Row(&held)
	if err != nil {
		return err
	}
	if !held {
		return errTeamspaceNotMember
	}
	return nil
}
