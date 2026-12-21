package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A moved workspace's groups and the settings on its people go with it too,
// so that a page or a teamspace shared with a group, and a database
// property's exception for one — which may keep its people from values the
// rest see — hold on the new server for the same people. Each group is made
// again under its ID with the people the move paired who are in the
// workspace here, before the teamspace places and the limits that name it
// go in (applyWorkspaceMovePageLimits); its page shares come with the others
// (applyWorkspaceMoveAccess). The workspace's default teamspaces, which hold
// everyone, go on the teamspaces made of them, with whether only its owners
// make teamspaces; a restricted member, whom open and default teamspaces
// keep out, stays restricted; and an owner — the one the workspace names
// or a member owning it beside them (workspace_owner_members.go) — owns it
// there too, beside whoever takes it in. A group whose ID this server
// already gives another workspace isn't made, and what names it goes
// without.

// workspaceMoveGroup is a group of the workspace with its people.
type workspaceMoveGroup struct {
	ID      string                     `db:"id" json:"id"`
	Name    string                     `db:"name" json:"name"`
	Icon    string                     `db:"icon" json:"icon,omitempty"`
	Members []workspaceMoveGroupMember `db:"-" json:"members,omitempty"`
}

// workspaceMoveGroupMember is a person in a group, by the old server's account.
type workspaceMoveGroupMember struct {
	GroupID string `db:"group_id" json:"-"`
	UserID  string `db:"user_id" json:"userId"`
	Role    string `db:"role" json:"role"`
}

// workspaceMoveTeamspaceSettings is the workspace's teamspace settings.
type workspaceMoveTeamspaceSettings struct {
	DefaultTeamspaceIDs []string `json:"defaultTeamspaceIds,omitempty"`
	OwnersOnlyCreate    bool     `json:"ownersOnlyCreate,omitempty"`
}

// workspaceMoveGroupsSQL selects the groups that go: the workspace's own,
// and of the company's the ones a share, a teamspace or a property's rule
// there names. The new server has no such company group, so one is made there
// as the workspace's own, with the people it had when the workspace moved.
var workspaceMoveGroupsSQL = workspaceGroupRowsSQL("{:workspace}", func(id, _ string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_workspace_permission_groups}} [[kept]] WHERE [[kept]].[[id]] = ` + id + `)
		OR ` + id + ` IN (SELECT [[principal_id]] FROM {{leafen_page_permissions}}
				WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'group'
			UNION SELECT [[principal_id]] FROM {{leafen_database_shares}}
				WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'group'
			UNION SELECT [[principal_id]] FROM {{leafen_teamspace_members}}
				WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'group' AND [[deleted_at]] = 0
			UNION SELECT [[principal_id]] FROM {{leafen_database_property_access_exceptions}}
				WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'group'))`
})

// collectWorkspaceMoveGroups reads them on the old server; the groups are
// few, each with its people.
func collectWorkspaceMoveGroups(app core.App, workspaceID string, access *workspaceMoveAccess) error {
	params := dbx.Params{"workspace": workspaceID}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[name]], [[icon]] FROM (` + workspaceMoveGroupsSQL + `) ORDER BY [[created_at]], [[id]]`).
		Bind(params).All(&access.Groups); err != nil {
		return err
	}
	members := []workspaceMoveGroupMember{}
	if err := app.DB().NewQuery(`
		SELECT [[group_id]], [[user_id]], [[role]] FROM (` + workspaceGroupSeatsSQL("{:workspace}", func(group, _ string) string {
		return group + ` IN (SELECT [[id]] FROM (` + workspaceMoveGroupsSQL + `))`
	}) + `) ORDER BY [[group_id]], [[user_id]]`).
		Bind(params).All(&members); err != nil {
		return err
	}
	byGroup := map[string]int{}
	for index, group := range access.Groups {
		byGroup[group.ID] = index
	}
	for _, member := range members {
		if index, found := byGroup[member.GroupID]; found {
			access.Groups[index].Members = append(access.Groups[index].Members, member)
		}
	}
	settings := storedTeamspaceSettings{}
	err := app.DB().NewQuery(`
		SELECT [[workspace_id]], [[default_teamspace_ids]], [[owners_only_create]], [[revision]], [[updated_by]], [[updated_at]]
		FROM {{leafen_teamspace_settings}} WHERE [[workspace_id]] = {:workspace}`).Bind(params).One(&settings)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if ids := settings.defaultIDs(); err == nil && (len(ids) > 0 || settings.OwnersOnlyCreate) {
		access.TeamspaceSettings = &workspaceMoveTeamspaceSettings{DefaultTeamspaceIDs: ids, OwnersOnlyCreate: settings.OwnersOnlyCreate}
	}
	if err := app.DB().NewQuery(`
		SELECT [[user_id]] FROM {{leafen_workspace_restricted_members}} WHERE [[workspace_id]] = {:workspace} ORDER BY [[user_id]]`).
		Bind(params).Column(&access.Restricted); err != nil {
		return err
	}
	return app.DB().NewQuery(`SELECT [[user_id]] FROM (` + workspaceOwnersSQL("{:workspace}") + `) ORDER BY [[user_id]]`).
		Bind(params).Column(&access.Owners)
}

// applyWorkspaceMoveGroup makes a group again on the new server, with its
// paired people who are the workspace's owner or members here.
func applyWorkspaceMoveGroup(app core.App, workspaceID, ownerID string, group workspaceMoveGroup, paired map[string]string, now int64) error {
	name := strings.TrimSpace(group.Name)
	if len(group.ID) != 15 || name == "" || utf8.RuneCountInString(name) > 200 {
		return nil
	}
	// This server has the company group itself: what names it holds as it did.
	var company bool
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_company_groups}} WHERE [[id]] = {:id})`).
		Bind(dbx.Params{"id": group.ID}).Row(&company); err != nil || company {
		return err
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_permission_groups}}
			([[id]],[[workspace_id]],[[name]],[[icon]],[[normalized_name]],[[revision]],[[created_at]],[[updated_at]],[[created_by]],[[updated_by]])
		VALUES ({:id},{:workspace},{:name},{:icon},{:normalized},1,{:now},{:now},{:owner},{:owner})
		ON CONFLICT DO NOTHING`).Bind(dbx.Params{"id": group.ID, "workspace": workspaceID, "name": name,
		"icon": withoutHeldIconFile(group.Icon), "normalized": strings.ToLower(name), "now": now, "owner": ownerID}).Execute(); err != nil {
		return err
	}
	for _, member := range group.Members {
		user, role := paired[member.UserID], member.Role
		if user == "" {
			continue
		}
		if role != "owner" {
			role = "member"
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_workspace_permission_group_members}}
				([[group_id]],[[user_id]],[[role]],[[revision]],[[created_at]],[[updated_at]],[[updated_by]])
			SELECT g.[[id]],{:user},{:role},1,{:now},{:now},{:owner}
			FROM {{leafen_workspace_permission_groups}} g JOIN {{leafen_workspaces}} w ON w.[[id]] = g.[[workspace_id]]
			WHERE g.[[id]] = {:group} AND g.[[workspace_id]] = {:workspace} AND g.[[deleted_at]] IS NULL
				AND ({:user} = w.[[workspace_owner]] OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} m
					WHERE m.[[workspace_id]] = w.[[id]] AND m.[[user_id]] = {:user}))
			ON CONFLICT DO NOTHING`).Bind(dbx.Params{"group": group.ID, "workspace": workspaceID, "user": user,
			"role": role, "now": now, "owner": ownerID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// applyWorkspaceMoveRestricted keeps a paired restricted member restricted.
func applyWorkspaceMoveRestricted(app core.App, workspaceID, ownerID, user string, now int64) error {
	if user == "" {
		return nil
	}
	if _, err := setWorkspaceMemberRestricted(app, workspaceID, user, ownerID, true, now); err != nil &&
		!errors.Is(err, errWorkspaceRestrictedMemberTarget) {
		return err
	}
	return nil
}

// applyWorkspaceMoveOwner makes a paired owner an owner of the workspace
// here as its owners make one (markWorkspaceOwnerMember), by whoever takes
// it in: the person they were paired with is a member here by then. One
// paired with whoever takes it in, or with the owner it names, owns it
// already.
func applyWorkspaceMoveOwner(app core.App, authorization workspaceAuthorization, user string, now int64) error {
	if user == "" || user == authorization.PrincipalID || user == authorization.WorkspaceOwnerID {
		return nil
	}
	if _, err := markWorkspaceOwnerMember(app, authorization, user, true, now); err != nil &&
		!errors.Is(err, errWorkspaceOwnerMemberTarget) {
		return err
	}
	return nil
}

// workspaceMoveGroupHere is an SQL expression, true when the group the
// given expression names is one of the workspace's here.
func workspaceMoveGroupHere(group string) string {
	return workspaceGroupSQL("{:workspace}", group)
}

// applyWorkspaceMoveTeamspaceSettings puts the workspace's default
// teamspaces on the teamspaces made of them here — beside any this
// workspace had — and whether only its owners make teamspaces.
func applyWorkspaceMoveTeamspaceSettings(app core.App, workspaceID, ownerID string, settings *workspaceMoveTeamspaceSettings,
	teamspaces map[string]string, now int64) error {
	if settings == nil {
		return nil
	}
	current := storedTeamspaceSettings{}
	err := app.DB().NewQuery(`
		SELECT [[workspace_id]], [[default_teamspace_ids]], [[owners_only_create]], [[revision]], [[updated_by]], [[updated_at]]
		FROM {{leafen_teamspace_settings}} WHERE [[workspace_id]] = {:workspace}`).Bind(dbx.Params{"workspace": workspaceID}).One(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	defaults := current.defaultIDs()
	for _, id := range settings.DefaultTeamspaceIDs {
		made := teamspaces[id]
		if made == "" {
			made = id
		}
		// A default teamspace is one in use here that not only its members see.
		var usable int
		if err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_teamspaces}} WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspace}
				AND [[deleted_at]] = 0 AND [[archived_at]] = 0 AND [[access]] != {:private}`).
			Bind(dbx.Params{"id": made, "workspace": workspaceID, "private": teamspaceAccessPrivate}).Row(&usable); err != nil {
			return err
		}
		if usable == 1 {
			defaults = appendDefaultTeamspace(defaults, made)
		}
	}
	listed, err := json.Marshal(defaults)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_teamspace_settings}}
			([[workspace_id]],[[default_teamspace_ids]],[[owners_only_create]],[[revision]],[[updated_by]],[[updated_at]])
		VALUES ({:workspace},{:defaults},{:ownersOnly},2,{:owner},{:now})
		ON CONFLICT ([[workspace_id]]) DO UPDATE SET [[default_teamspace_ids]]=excluded.[[default_teamspace_ids]],
			[[owners_only_create]]=excluded.[[owners_only_create]],[[revision]]=[[revision]]+1,
			[[updated_by]]=excluded.[[updated_by]],[[updated_at]]=excluded.[[updated_at]]`).
		Bind(dbx.Params{"workspace": workspaceID, "defaults": string(listed), "ownersOnly": settings.OwnersOnlyCreate || current.OwnersOnlyCreate,
			"owner": ownerID, "now": now}).Execute()
	return err
}
