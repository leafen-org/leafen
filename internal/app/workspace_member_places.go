package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// clearWorkspacePlacesAfterLeaving takes, in the transaction that takes a
// member out of a workspace or lets them leave it, their places in it with
// them: every teamspace of the workspace they are in by name, as owner or
// member, and its permission groups — as an organization's removal
// does (organization_member_removal.go). A teamspace they alone owned goes
// to the workspace's owner, so none is left with no owner or with one who
// is gone (2026-12-02: a person taken out stayed in three teamspaces, as an
// account with no name, one of them as its owner, and each had to be found
// and taken out by hand). Their apps leave with the organization's last
// ordinary workspace (revokeAppWorkspacesAfterLeaving). Several people
// leaving together (an app's people when it goes to the trash) go in the
// same few statements as one: a teamspace they owned with no one else passes
// once, and the statements don't grow with them. What the workspace's page
// rules gave them goes too, by the way they left (workspace_left_members.go),
// and, unless they left by themselves, the invitation waiting for them
// (share_person_taken_off.go).
func clearWorkspacePlacesAfterLeaving(txApp core.App, workspaceID, way string, userIDs ...string) error {
	if len(userIDs) == 0 {
		return nil
	}
	leaving, err := json.Marshal(userIDs)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	params := dbx.Params{"workspace": workspaceID, "users": string(leaving), "now": now, "way": way}
	for _, statement := range []string{
		// Their teamspaces they alone own pass to the workspace's owner, a member of it from now on.
		`INSERT INTO {{leafen_teamspace_members}}
			([[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],[[workspace_member_id]],
			 [[role]],[[revision]],[[deleted_at]],[[created_by]],[[created_at]],[[updated_at]])
		SELECT substr(lower(hex(randomblob(8))),1,15),[[held]].[[workspace_id]],[[held]].[[teamspace_id]],'user',
			[[workspace]].[[workspace_owner]],[[workspace]].[[workspace_owner]],'owner',1,0,MIN([[held]].[[principal_id]]),{:now},{:now}
		FROM {{leafen_teamspace_members}} [[held]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[held]].[[workspace_id]]
		WHERE [[held]].[[workspace_id]] = {:workspace} AND [[held]].[[principal_type]] = 'user'
			AND [[held]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:users})) AND [[held]].[[role]] = 'owner' AND [[held]].[[deleted_at]] = 0
			AND [[workspace]].[[workspace_owner]] NOT IN (SELECT [[value]] FROM json_each({:users}))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_teamspace_members}} [[other]]
				WHERE [[other]].[[teamspace_id]] = [[held]].[[teamspace_id]] AND [[other]].[[role]] = 'owner' AND [[other]].[[deleted_at]] = 0
					AND NOT ([[other]].[[principal_type]] = 'user' AND [[other]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:users}))))
		GROUP BY [[held]].[[teamspace_id]]
		ON CONFLICT ([[teamspace_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
			[[role]]='owner',[[page_role]]='',[[revision]]=[[revision]]+1,[[deleted_at]]=0,[[updated_at]]=excluded.[[updated_at]]`,
		`UPDATE {{leafen_teamspace_members}} SET [[deleted_at]] = {:now}, [[revision]] = [[revision]] + 1, [[updated_at]] = {:now},
			[[taken_out_at]] = CASE WHEN {:way} = '` + workspaceLeftBySelf + `' THEN [[taken_out_at]] ELSE {:now} END
		WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'user' AND [[deleted_at]] = 0
			AND [[principal_id]] IN (SELECT [[value]] FROM json_each({:users}))`,
		`DELETE FROM {{leafen_workspace_permission_group_members}} WHERE [[user_id]] IN (SELECT [[value]] FROM json_each({:users}))
			AND [[group_id]] IN (SELECT [[id]] FROM {{leafen_workspace_permission_groups}} WHERE [[workspace_id]] = {:workspace})`,
	} {
		if _, err := txApp.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	if way != workspaceLeftBySelf {
		if err := withdrawInvitationsOfTaken(txApp, `[[workspace_id]] = {:workspace}`, params, userIDs, now); err != nil {
			return err
		}
	}
	if err := noteWorkspaceLeaving(txApp, workspaceID, way, userIDs); err != nil {
		return err
	}
	return revokeAppWorkspacesAfterLeaving(txApp, workspaceID, userIDs...)
}
