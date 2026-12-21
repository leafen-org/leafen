//go:build !leafen_noapps

package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A task about a page goes to someone of that page's workspace. An app asked
// for the people it may name about a page (GET /app-people?page=) keeps, of
// those it may name in the organization, the workspace's people as a person
// picker there offers them (organization_people_workspace.go) — its owner and
// members — so an approvals app offers none of the members of a client's own
// workspace as approvers of a quote in the studio's, which they couldn't open,
// as it once did. The workspace's guests decide nothing there: they are the
// organization's guests, who use no app, or people of another workspace a
// page was shared with. A reader who is a restricted member of the workspace,
// or reads the page only by its share, sees only those they share a place
// with (restricted_member_people.go), as in that workspace's pickers.

// appPeopleOfPage lists the IDs of the people a task about the page may go
// to, as its reader sees them; permission denied when the reader doesn't read
// the page or it is another organization's.
func appPeopleOfPage(app core.App, readerID, organizationID, pageID string) ([]string, error) {
	page, err := authorizePageAccessRole(app, readerID, pageID, pageAccessRoleView)
	if err != nil {
		return nil, err
	}
	workspaceID := page.Workspace.WorkspaceID
	var organization string
	err = app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Row(&organization)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && organization != organizationID) {
		return nil, permissionDenied()
	}
	if err != nil {
		return nil, err
	}
	narrowed := true
	if member, err := authorizeWorkspace(app, readerID, workspaceID, permissionWorkspaceRead); err == nil {
		narrowed = member.Restricted
	} else if !isPermissionDenied(err) {
		return nil, err
	}
	params := dbx.Params{"workspaceId": workspaceID, "readerId": readerID}
	among, err := restrictedPeopleKept(app, params, narrowed, "[[people]].[[user_id]]")
	if err != nil {
		return nil, err
	}
	if among != "" {
		among = ` WHERE ` + among
	}
	ids := []string{}
	err = app.DB().NewQuery(`
		SELECT DISTINCT [[people]].[[user_id]] FROM (
			SELECT [[workspace_owner]] AS [[user_id]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}
			UNION SELECT [[user_id]] FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = {:workspaceId}
		) [[people]]` + among).
		Bind(params).Column(&ids)
	if ids == nil {
		ids = []string{}
	}
	return ids, err
}

// appPeopleAmong keeps, of those asked after (all, when nil), the ones in of.
func appPeopleAmong(asked, of []string) []string {
	if asked == nil {
		return of
	}
	keep := make(map[string]bool, len(of))
	for _, id := range of {
		keep[id] = true
	}
	among := []string{}
	for _, id := range asked {
		if keep[id] {
			among = append(among, id)
		}
	}
	return among
}
