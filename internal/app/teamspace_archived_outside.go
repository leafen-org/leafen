package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An open teamspace archived goes on letting in the rest of its workspace, as
// it did: a link into a finished work goes on opening. One archived before it
// was so was shut to them by that, and an update opens nothing on its own: it
// stays shut, and those who may are asked which it is to be
// (readTeamspaceArchivedAsks).

const (
	// teamspaceArchivedOutsideUnsaid is one archived before, or in use: shut
	// while archived, and asked about.
	teamspaceArchivedOutsideUnsaid = 0
	teamspaceArchivedOutsideOpen   = 1
	// teamspaceArchivedOutsideShut is one someone said is to stay shut.
	teamspaceArchivedOutsideShut = 2
)

// teamspaceKeepsOutsideSQL is that a teamspace isn't shut by its being
// archived, for a query that reads leafen_teamspaces as a name.
func teamspaceKeepsOutsideSQL(teamspace string) string {
	return "(" + teamspace + ".[[archived_at]] = 0 OR " + teamspace + ".[[archived_outside]] = 1)"
}

// shutByArchive says a teamspace is archived and shut by it to everyone who
// isn't in it.
func (teamspace storedTeamspace) shutByArchive() bool {
	return teamspace.ArchivedAt != 0 && teamspace.ArchivedOutside != teamspaceArchivedOutsideOpen
}

// answersArchivedOutside says whether someone may say what an archived
// teamspace is to the rest of its workspace: an owner of it or of the
// workspace, where there is something to say — it lets them in while in use.
func answersArchivedOutside(teamspace storedTeamspace, decision teamspaceAccessDecisionWire, authority teamspaceAuthority) bool {
	return teamspace.ArchivedAt != 0 && teamspaceOutsideRole(teamspace) != teamspacePageRoleNone && !authority.Workspace.Restricted &&
		(decision.MembershipRole == teamspaceMemberRoleOwner || authority.Workspace.Role == workspaceRoleOwner)
}

// readTeamspaceArchivedAsks are the teamspaces archived before one stayed open
// that nobody has said of since, for whoever may.
func readTeamspaceArchivedAsks(
	ctx context.Context, app core.App, authority teamspaceAuthority, settings storedTeamspaceSettings,
) ([]teamspaceArchivedAskWire, error) {
	if authority.Workspace.Restricted {
		return nil, nil
	}
	rows := []storedTeamspace{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[name]],[[icon]],[[access]],[[open_page_role]],[[outside_access]],[[archived_at]],[[archived_outside]],[[revision]]
		FROM {{leafen_teamspaces}} INDEXED BY [[idx_leafen_teamspaces_workspace_archived]]
		WHERE [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0 AND [[archived_at]]>0
			AND [[archived_outside]]={:unsaid} AND [[access]]!='private' AND [[outside_access]]=1
		ORDER BY [[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{
		"workspaceId": authority.Workspace.WorkspaceID, "unsaid": teamspaceArchivedOutsideUnsaid, "limit": teamspaceCollectionWindow,
	}).All(&rows)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]string, len(rows))
	for index, row := range rows {
		ids[index] = row.ID
	}
	memberships, err := loadActorTeamspaceMembers(app, authority, ids)
	if err != nil {
		return nil, err
	}
	asks := []teamspaceArchivedAskWire{}
	for _, row := range rows {
		if answersArchivedOutside(row, decideTeamspaceAccess(row, settings, memberships, nil, authority), authority) {
			asks = append(asks, teamspaceArchivedAskWire{ID: row.ID, Name: row.Name, Icon: row.Icon, Revision: row.Revision, PageRole: teamspaceOutsideRole(row)})
		}
	}
	return asks, nil
}

// sayArchivedOutside keeps what an archived teamspace is to the rest of its
// workspace.
func sayArchivedOutside(app core.App, row storedTeamspace, action string) (teamspaceMutationResponse, error) {
	kept := teamspaceArchivedOutsideShut
	if action == teamspaceActionOpenArchived {
		kept = teamspaceArchivedOutsideOpen
	}
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_teamspaces}} SET [[archived_outside]]={:kept},[[revision]]=[[revision]]+1
		WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[revision]]={:revision} AND [[deleted_at]]=0
	`).Bind(dbx.Params{"kept": kept, "id": row.ID, "workspaceId": row.WorkspaceID, "revision": row.Revision}).Execute()
	if err != nil {
		return teamspaceMutationResponse{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return teamspaceMutationResponse{}, errTeamspaceConflict
	}
	row.ArchivedOutside, row.Revision = kept, row.Revision+1
	return baseTeamspaceMutationResponse(row), nil
}
