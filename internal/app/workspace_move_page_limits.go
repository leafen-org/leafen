package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// What keeps people from pages and values on the old server goes with a
// moved workspace too, so the new server shows each person no more than the
// old one did: the roles a teamspace's owners, members and everyone else
// have on a page where its sharing sets them, a private page's owner's own
// role there (page_private_owner_role.go), a page's sharing unlinked from
// its parent's, and a database property's access rule with the exceptions
// that still name someone there. The bundle keeps every page's, data
// source's and property's ID, so each goes on the same one; a teamspace is
// made again under a new ID (workspace_import_archive_teamspaces.go), so a
// page's row goes on the teamspace the page is in here, and each paired
// person's place in a teamspace on the one made of it — their place is what
// a member's roles there keep them to. They go in as the moved pages are let
// out of the import (publishWorkspaceArchiveSettings), before anyone opens
// them, read from the lines the move carries (workspace_move_access_lines.go);
// the shares, which only give, come after (applyWorkspaceMoveAccess).
// The groups go in first (workspace_move_groups.go), so an exception or a
// teamspace place naming one holds for its people here; an app is no one a
// move pairs, so an exception naming one stays behind.

// workspaceMovePlaceRoles is a page's row of place roles.
type workspaceMovePlaceRoles struct {
	PageID      string `db:"page_id" json:"pageId"`
	TeamspaceID string `db:"teamspace_id" json:"teamspaceId,omitempty"`
	OwnerRole   string `db:"owner_role" json:"ownerRole"`
	MemberRole  string `db:"member_role" json:"memberRole"`
	OpenRole    string `db:"open_role" json:"openRole,omitempty"`
	// PrivateOwner is a private page's row, its owner's role there: it holds
	// for the page's owner here, whoever the move paired them with.
	PrivateOwner bool `db:"private_owner" json:"privateOwner,omitempty"`
}

// workspaceMovePropertyAccess is a database property's access rule.
type workspaceMovePropertyAccess struct {
	DataSourceID string                                  `db:"data_source_id" json:"dataSourceId"`
	PropertyID   string                                  `db:"property_id" json:"propertyId"`
	DefaultLevel string                                  `db:"default_level" json:"defaultLevel"`
	Exceptions   []storedDatabasePropertyAccessException `db:"-" json:"exceptions,omitempty"`
}

// collectWorkspaceMovePropertyAccess reads, on the old server, each
// database property's access rule and the exceptions that still name
// someone there.
func collectWorkspaceMovePropertyAccess(app core.App, workspaceID string, access *workspaceMoveAccess) error {
	params := dbx.Params{"workspace": workspaceID}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]], [[property_id]], [[default_level]] FROM {{leafen_database_property_access}}
		WHERE [[workspace_id]] = {:workspace} ORDER BY [[data_source_id]], [[property_id]]`).Bind(params).All(&access.PropertyAccess); err != nil {
		return err
	}
	exceptions := []storedDatabasePropertyAccessException{}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]], [[property_id]], [[principal_type]], [[principal_id]], [[level]]
		FROM {{leafen_database_property_access_exceptions}}
		WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] IN ('user', 'group', 'person_property')
		ORDER BY [[data_source_id]], [[property_id]], [[principal_type]], [[principal_id]]`).Bind(params).All(&exceptions); err != nil {
		return err
	}
	byRule := map[[2]string]int{}
	for index, rule := range access.PropertyAccess {
		byRule[[2]string{rule.DataSourceID, rule.PropertyID}] = index
	}
	for _, exception := range exceptions {
		if index, found := byRule[[2]string{exception.DataSourceID, exception.PropertyID}]; found {
			access.PropertyAccess[index].Exceptions = append(access.PropertyAccess[index].Exceptions, exception)
		}
	}
	return nil
}

// applyWorkspaceMovePageLimits puts them in on the new server, on the moved
// pages and their databases: each private page's row for whoever owns it
// here, each person's exception for the account the move paired them with,
// a group's for the group made again here, the groups and the settings on
// the workspace's people, its owners among them, with them
// (workspace_move_groups.go). A value this server doesn't take goes
// without, as an older server's does.
func applyWorkspaceMovePageLimits(app core.App, jobID string, authorization workspaceAuthorization, access *workspaceMoveAccess,
	people []workspaceImportPerson, now time.Time) error {
	if access == nil {
		return nil
	}
	workspaceID, ownerID := authorization.WorkspaceID, authorization.PrincipalID
	paired := map[string]string{}
	for _, person := range people {
		if person.TargetID != "" && person.PairOf == "" {
			paired[person.SourceID] = person.TargetID
		}
	}
	at := now.UnixMilli()
	places, err := startWorkspaceMoveTeamspacePlaces(app, jobID, workspaceID, ownerID, paired, at)
	if err != nil {
		return err
	}
	var settings *workspaceMoveTeamspaceSettings
	if err := eachWorkspaceMoveAccessLine(app.DataDir(), access, 0, func(line workspaceMoveAccessLine, _ int64) (bool, error) {
		switch {
		case line.Group != nil:
			return true, applyWorkspaceMoveGroup(app, workspaceID, ownerID, *line.Group, paired, at)
		case line.Restricted != "":
			return true, applyWorkspaceMoveRestricted(app, workspaceID, ownerID, paired[line.Restricted], at)
		case line.Owner != "":
			return true, applyWorkspaceMoveOwner(app, authorization, paired[line.Owner], at)
		case line.TeamspaceSettings != nil:
			settings = line.TeamspaceSettings
		case line.Teamspace != nil:
			return true, places.put(*line.Teamspace)
		case line.PageRole != nil:
			return true, applyWorkspaceMovePlaceRoles(app, workspaceID, ownerID, *line.PageRole, at)
		case line.Unlink != "":
			_, err := app.DB().NewQuery(`
				INSERT INTO {{leafen_page_share_unlinks}} ([[page_id]],[[workspace_id]],[[unlinked_at]])
				SELECT [[id]],[[workspace]],{:now} FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace}
				ON CONFLICT ([[page_id]]) DO NOTHING`).Bind(dbx.Params{"page": line.Unlink, "workspace": workspaceID, "now": at}).Execute()
			return true, err
		case line.Property != nil:
			return true, applyWorkspaceMovePropertyAccess(app, workspaceID, ownerID, *line.Property, paired, at)
		}
		return true, nil
	}); err != nil {
		return err
	}
	if err := places.finish(); err != nil {
		return err
	}
	return applyWorkspaceMoveTeamspaceSettings(app, workspaceID, ownerID, settings, places.teamspaces, at)
}

// applyWorkspaceMovePlaceRoles puts a page's row of place roles in.
func applyWorkspaceMovePlaceRoles(app core.App, workspaceID, ownerID string, role workspaceMovePlaceRoles, at int64) error {
	if !workspaceMoveRole(role.OwnerRole, false) || !workspaceMoveRole(role.MemberRole, false) || !workspaceMoveRole(role.OpenRole, true) ||
		role.PrivateOwner && role.TeamspaceID != "" {
		return nil
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_teamspace_roles}}
			([[page_id]],[[workspace_id]],[[teamspace_id]],[[owner_role]],[[member_role]],[[open_role]],[[private_owner_id]],[[updated_by]],[[updated_at]])
		SELECT [[id]],[[workspace]],[[teamspace_id]],{:ownerRole},{:memberRole},{:openRole},
			CASE WHEN {:private} THEN [[private_owner_id]] ELSE '' END,{:owner},{:now}
		FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace}
			AND ([[teamspace_id]] != '') = {:inTeamspace} AND (NOT {:private} OR [[private_owner_id]] != '')
		ON CONFLICT ([[page_id]]) DO UPDATE SET [[teamspace_id]]=excluded.[[teamspace_id]],[[owner_role]]=excluded.[[owner_role]],
			[[member_role]]=excluded.[[member_role]],[[open_role]]=excluded.[[open_role]],[[private_owner_id]]=excluded.[[private_owner_id]]`).
		Bind(dbx.Params{"page": role.PageID, "workspace": workspaceID, "inTeamspace": role.TeamspaceID != "", "ownerRole": role.OwnerRole,
			"memberRole": role.MemberRole, "openRole": role.OpenRole, "private": role.PrivateOwner, "owner": ownerID, "now": at}).
		Execute()
	return err
}

// applyWorkspaceMovePropertyAccess puts a property's access rule in, with
// its exceptions for the people and groups here.
func applyWorkspaceMovePropertyAccess(app core.App, workspaceID, ownerID string, rule workspaceMovePropertyAccess,
	paired map[string]string, at int64) error {
	if _, known := propertyAccessRank[rule.DefaultLevel]; !known && rule.DefaultLevel != propertyAccessInherit {
		return nil
	}
	result, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_database_property_access}}
			([[data_source_id]],[[property_id]],[[workspace_id]],[[default_level]],[[updated_by]],[[updated_at]])
		SELECT [[data_source_id]],[[id]],[[workspace_id]],{:level},{:owner},{:now} FROM {{leafen_database_properties}}
		WHERE [[id]] = {:property} AND [[data_source_id]] = {:source} AND [[workspace_id]] = {:workspace}
		ON CONFLICT ([[data_source_id]],[[property_id]]) DO UPDATE SET [[default_level]]=excluded.[[default_level]]`).
		Bind(dbx.Params{"source": rule.DataSourceID, "property": rule.PropertyID, "workspace": workspaceID,
			"level": rule.DefaultLevel, "owner": ownerID, "now": at}).Execute()
	if err != nil {
		return err
	}
	if added, _ := result.RowsAffected(); added == 0 {
		return nil
	}
	for _, exception := range rule.Exceptions {
		principal := exception.PrincipalID
		switch exception.PrincipalType {
		case propertyAccessPrincipalUser:
			principal = paired[principal]
		case propertyAccessPrincipalGroup:
			var here bool
			if err := app.DB().NewQuery(`SELECT ` + workspaceMoveGroupHere("{:group}")).
				Bind(dbx.Params{"group": principal, "workspace": workspaceID}).Row(&here); err != nil {
				return err
			}
			if !here {
				continue
			}
		case propertyAccessPrincipalProperty:
		default:
			continue
		}
		if _, known := propertyAccessRank[exception.Level]; !known || principal == "" {
			continue
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_database_property_access_exceptions}}
				([[data_source_id]],[[property_id]],[[workspace_id]],[[principal_type]],[[principal_id]],[[level]])
			VALUES ({:source},{:property},{:workspace},{:type},{:principal},{:level})
			ON CONFLICT ([[data_source_id]],[[property_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET [[level]]=excluded.[[level]]`).
			Bind(dbx.Params{"source": rule.DataSourceID, "property": rule.PropertyID, "workspace": workspaceID,
				"type": exception.PrincipalType, "principal": principal, "level": exception.Level}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// publishWorkspaceArchiveSettings puts in, as an archive's pages are let
// out of its import, the settings that go on them: its wikis', its task
// databases' and page layouts, and a moved workspace's limits on who sees
// what. What of them can't is told in the import's left out places.
func publishWorkspaceArchiveSettings(
	txApp core.App, jobID string, authorization workspaceAuthorization, payload *workspaceImportJobPayload, now time.Time,
) error {
	if err := publishWorkspaceArchiveWikis(txApp, jobID, authorization, now); err != nil {
		return err
	}
	if err := publishWorkspaceArchiveVerificationPairs(txApp, jobID, authorization, now); err != nil {
		return err
	}
	if err := publishWorkspaceArchiveTaskSettings(txApp, jobID, authorization, now, payload.KeepIDs, &payload.LeftOut); err != nil {
		return err
	}
	return applyWorkspaceMovePageLimits(txApp, jobID, authorization, payload.MoveAccess, payload.People, now)
}

// workspaceMoveRole is whether a role a move brings is one a page's row
// holds; an empty string (the teamspace's own) only where open says it may be.
func workspaceMoveRole(role string, open bool) bool {
	return role == teamspacePageRoleNone || validPublicMutationRole(role) || open && role == ""
}

// workspaceMoveTeamspacePlaces puts each paired person, and each group made
// again here, in the teamspaces they were in there, each now the one the
// import made of it — its mutation receipt names it — or one of that ID
// here. The import made the importer each one's owner; where they are
// paired with someone who was in it they keep that person's place, and where
// nobody paired with them was, they leave it while a paired owner keeps it:
// the importer saw no more there.
type workspaceMoveTeamspacePlaces struct {
	app                         core.App
	jobID, workspaceID, ownerID string
	paired                      map[string]string
	now                         int64
	made                        []struct {
		Archived string `db:"archived"`
		Made     string `db:"made"`
	}
	// teamspaces are those the import made, by archived ID.
	teamspaces, kept map[string]string
}

// workspaceMoveOtherOwners says the teamspace has an owner beside the importer.
const workspaceMoveOtherOwners = `EXISTS (SELECT 1 FROM {{leafen_teamspace_members}} [[other]] WHERE [[other]].[[teamspace_id]] = {:teamspace}
	AND [[other]].[[deleted_at]] = 0 AND [[other]].[[role]] = 'owner' AND NOT ([[other]].[[principal_type]] = 'user' AND [[other]].[[principal_id]] = {:owner}))`

func startWorkspaceMoveTeamspacePlaces(app core.App, jobID, workspaceID, ownerID string, paired map[string]string, now int64) (*workspaceMoveTeamspacePlaces, error) {
	places := &workspaceMoveTeamspacePlaces{app: app, jobID: jobID, workspaceID: workspaceID, ownerID: ownerID, paired: paired, now: now,
		teamspaces: map[string]string{}, kept: map[string]string{}}
	prefix := "workspace-import:" + jobID + ":"
	if err := app.DB().NewQuery(`
		SELECT substr([[request_id]], length({:prefix}) + 1) AS archived, json_extract([[response_json]], '$.teamspaceId') AS made
		FROM {{leafen_teamspace_mutation_receipts}}
		WHERE [[workspace_id]] = {:workspace} AND substr([[request_id]], 1, length({:prefix})) = {:prefix}`).
		Bind(dbx.Params{"workspace": workspaceID, "prefix": prefix}).All(&places.made); err != nil {
		return nil, err
	}
	for _, row := range places.made {
		places.teamspaces[row.Archived] = row.Made
	}
	return places, nil
}

// put puts one place in.
func (places *workspaceMoveTeamspacePlaces) put(place workspaceMoveTeamspaceMember) error {
	app, teamspace := places.app, places.teamspaces[place.TeamspaceID]
	if teamspace == "" {
		teamspace = place.TeamspaceID
	}
	params := dbx.Params{"id": security.RandomString(15), "workspace": places.workspaceID, "teamspace": teamspace,
		"role": place.Role, "pageRole": workspaceMovePageRole(place), "owner": places.ownerID, "now": places.now}
	if place.PrincipalType == "group" {
		params["group"] = place.UserID
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_teamspace_members}}
				([[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],[[workspace_member_id]],
				 [[role]],[[page_role]],[[revision]],[[deleted_at]],[[created_by]],[[created_at]],[[updated_at]])
			SELECT {:id},{:workspace},[[id]],'group',{:group},{:group},{:role},{:pageRole},1,0,{:owner},{:now},{:now}
			FROM {{leafen_teamspaces}} WHERE [[id]] = {:teamspace} AND [[workspace_id]] = {:workspace} AND ` + workspaceMoveGroupHere("{:group}") + `
			ON CONFLICT ([[teamspace_id]],[[principal_type]],[[principal_id]]) DO NOTHING`).Bind(params).Execute()
		return err
	}
	user := places.paired[place.UserID]
	if user == "" {
		return nil
	}
	params["user"] = user
	if user == places.ownerID {
		places.kept[teamspace] = teamspace
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_teamspace_members}} SET [[role]] = {:role}, [[page_role]] = {:pageRole}
			WHERE [[teamspace_id]] = {:teamspace} AND [[principal_type]] = 'user' AND [[principal_id]] = {:owner} AND [[deleted_at]] = 0
				AND ({:role} = 'owner' OR ` + workspaceMoveOtherOwners + `)`).Bind(params).Execute(); err != nil {
			return err
		}
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_teamspace_members}}
			([[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],[[workspace_member_id]],
			 [[role]],[[page_role]],[[revision]],[[deleted_at]],[[created_by]],[[created_at]],[[updated_at]])
		SELECT {:id},{:workspace},[[id]],'user',{:user},{:user},{:role},{:pageRole},1,0,{:owner},{:now},{:now}
		FROM {{leafen_teamspaces}} WHERE [[id]] = {:teamspace} AND [[workspace_id]] = {:workspace}
		ON CONFLICT ([[teamspace_id]],[[principal_type]],[[principal_id]]) DO NOTHING`).
		Bind(params).Execute()
	return err
}

// finish has the importer leave the teamspaces the import made where nobody
// paired with them was, while a paired owner keeps each.
func (places *workspaceMoveTeamspacePlaces) finish() error {
	for _, row := range places.made {
		if row.Made == "" || places.kept[row.Made] != "" {
			continue
		}
		if _, err := places.app.DB().NewQuery(`
			UPDATE {{leafen_teamspace_members}} SET [[deleted_at]] = {:now}, [[revision]] = [[revision]] + 1, [[updated_at]] = {:now}
			WHERE [[teamspace_id]] = {:teamspace} AND [[principal_type]] = 'user' AND [[principal_id]] = {:owner} AND [[deleted_at]] = 0
				AND ` + workspaceMoveOtherOwners).Bind(dbx.Params{"teamspace": row.Made, "owner": places.ownerID, "now": places.now}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
