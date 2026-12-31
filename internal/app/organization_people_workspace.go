package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person picker in a workspace offers that workspace's people: its
// members and its guests, no one else. An organization holds its owner's workspaces, so its people
// are more than one workspace's: a search asked for one workspace
// (?workspace=) finds only the people of that workspace among them.

// workspacePickPeople lists the IDs of the people a picker in the workspace
// offers its reader: its owner and members, and its guests — the accounts its
// live pages are shared with — or, for a restricted member, those of them they share a place
// with (restricted_member_people.go). The workspace must be the
// organization's and one the reader reads, as a member or as a guest.
func workspacePickPeople(app core.App, readerID, organizationID, workspaceID string) ([]string, error) {
	var organization string
	err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}`).
		Bind(dbx.Params{"workspaceId": workspaceID}).Row(&organization)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && organization != organizationID) {
		return nil, permissionDenied()
	}
	if err != nil {
		return nil, err
	}
	restricted := false
	if member, err := authorizeWorkspace(app, readerID, workspaceID, permissionWorkspaceRead); err == nil {
		restricted = member.Restricted
	} else if !isPermissionDenied(err) {
		return nil, err
	} else if guest, err := hasBootstrapGuestShare(app, readerID, workspaceID); err != nil {
		return nil, err
	} else if !guest {
		return nil, permissionDenied()
	}
	params := dbx.Params{"workspaceId": workspaceID, "readerId": readerID}
	narrowed, err := restrictedPeopleKept(app, params, restricted, "[[people]].[[user_id]]")
	if err != nil {
		return nil, err
	}
	if narrowed != "" {
		narrowed = ` WHERE ` + narrowed
	}
	ids := []string{}
	err = app.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT DISTINCT [[people]].[[user_id]] FROM (
			SELECT [[workspace_owner]] AS [[user_id]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}
			UNION SELECT [[user_id]] FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = {:workspaceId}
			UNION SELECT [[account_id]] FROM [[guest_share]] WHERE [[account_id]] IS NOT NULL
		) [[people]]` + narrowed).
		Bind(params).Column(&ids)
	return ids, err
}

// organizationPeopleOfRestricted is whom an organization's member finds
// across it where every workspace of it they are a member of has them as a
// restricted member: the people those workspaces' pickers show them, by name
// alone, as each does asked for itself. False for anyone else, who finds the
// organization's people — its owners and admins, and a full member of one of
// its workspaces.
func organizationPeopleOfRestricted(app core.App, readerID, organizationID, role string) ([]string, bool, error) {
	if role != organizationRoleMember {
		return nil, false, nil
	}
	seats := []struct {
		WorkspaceID string `db:"workspace_id"`
		Restricted  bool   `db:"restricted"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[workspace]].[[id]] AS [[workspace_id]],
			[[workspace]].[[workspace_owner]] != {:readerId} AND ` + workspaceRestrictedMemberSQL("[[workspace]].[[id]]", "{:readerId}") + ` AS [[restricted]]
		FROM {{leafen_workspaces}} [[workspace]]
		WHERE [[workspace]].[[organization]] = {:organizationId} AND ([[workspace]].[[workspace_owner]] = {:readerId} OR [[workspace]].[[id]] IN (
			SELECT [[workspace_id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] = {:readerId}))
	`).Bind(dbx.Params{"readerId": readerID, "organizationId": organizationID}).All(&seats); err != nil {
		return nil, false, err
	}
	people := []string{}
	for _, seat := range seats {
		if !seat.Restricted {
			return nil, false, nil
		}
		shown, err := workspacePickPeople(app, readerID, organizationID, seat.WorkspaceID)
		if err != nil {
			return nil, false, err
		}
		people = append(people, shown...)
	}
	return people, len(seats) > 0, nil
}
