package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Deleting an account deletes the workspaces its person owns alone; a
// workspace they own with another owner stays with that owner, as their
// leaving it would leave it (passWorkspaceFromLeavingOwner): its owner
// alone, the deletion's window lists the workspace and deletes the account
// and it; with another owner, it lists none and deletes the account,
// removed from the workspaces it shares.
// The deletion's preview lists it among the workspaces they leave, and the
// deletion passes it on before the account goes. When the person also owns
// the organization holding it, the organization passes with it, to the first
// owner who takes one of its workspaces, so no workspace is left in an
// organization whose owner is gone — and a deletion that went ahead before,
// deleting the workspace, isn't refused for the organization holding
// another's workspace now.

// accountOwnedWorkspaceSQL is true of a workspace the user owns alone, which
// deleting their account deletes.
var accountOwnedWorkspaceSQL = `(([[workspace]].[[workspace_owner]]={:userId} AND ` + workspaceOwnedAloneSQL("[[workspace]]") + `)
	OR ([[workspace]].[[workspace_owner]]='' AND [[workspace]].[[owner]]={:userId}))`

// accountLeftWorkspaceSQL is true of a workspace the user leaves as their
// account goes: one they are a member of, or name beside another owner.
var accountLeftWorkspaceSQL = `(NOT ` + accountOwnedWorkspaceSQL + ` AND ([[workspace]].[[workspace_owner]]={:userId}
	OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} AS [[membership]]
		WHERE [[membership]].[[workspace_id]]=[[workspace]].[[id]] AND [[membership]].[[user_id]]={:userId})))`

// passAccountSharedWorkspaces hands each workspace the user names beside
// another owner to that owner, and an organization of theirs holding one to
// the first owner who takes one there.
func passAccountSharedWorkspaces(app core.App, userID string) error {
	shared := []struct {
		ID                string `db:"id"`
		OrganizationID    string `db:"organization"`
		OrganizationOwner string `db:"organization_owner"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[workspace]].[[id]], [[workspace]].[[organization]],
			COALESCE([[organization]].[[owner]], '') AS [[organization_owner]]
		FROM {{leafen_workspaces}} AS [[workspace]]
		LEFT JOIN {{leafen_organizations}} AS [[organization]] ON [[organization]].[[id]]=[[workspace]].[[organization]]
		WHERE [[workspace]].[[workspace_owner]]={:userId} AND [[workspace]].[[deletion_job_id]]=''
			AND NOT ` + workspaceOwnedAloneSQL("[[workspace]]") + `
		ORDER BY [[workspace]].[[id]]`).Bind(dbx.Params{"userId": userID}).All(&shared); err != nil {
		return err
	}
	passed := map[string]bool{}
	for _, workspace := range shared {
		if _, err := passWorkspaceFromLeavingOwner(app, userID, workspace.ID, userID); err != nil {
			return err
		}
		if workspace.OrganizationOwner != userID || passed[workspace.OrganizationID] {
			continue
		}
		successor, err := loadWorkspacePermissionOwner(app, workspace.ID)
		if err != nil {
			return err
		}
		if err := transferOrganizationOwnershipInTransaction(app, administratorOrganizationOwnershipTransfer{
			ActorID: userID, PreviousOwnerID: userID, OwnerID: successor, OrganizationID: workspace.OrganizationID,
		}); err != nil {
			return err
		}
		passed[workspace.OrganizationID] = true
	}
	return nil
}
