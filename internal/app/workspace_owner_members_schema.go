package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 910 lets a workspace have several owners
// (workspace_owner_members.go): a member marked here is an owner beside the
// one the workspace names, and the mark goes with their membership.

const workspaceOwnerMembersTable = "leafen_workspace_owner_members"

func ensureNativeWorkspaceOwnerMembersSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE {{leafen_workspace_owner_members}} (
		[[workspace_id]] TEXT NOT NULL,
		[[user_id]] TEXT NOT NULL,
		[[assigned_by]] TEXT NOT NULL,
		[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] > 0),
		PRIMARY KEY ([[workspace_id]], [[user_id]]),
		FOREIGN KEY ([[workspace_id]], [[user_id]])
			REFERENCES {{leafen_workspace_memberships}} ([[workspace_id]], [[user_id]]) ON DELETE CASCADE
	)`).Execute(); err != nil {
		return err
	}
	if err := trackInstanceProductExportSourceRevisions(app, workspaceOwnerMembersTable); err != nil {
		return err
	}
	return validateNativeWorkspaceOwnerMembersSchema(app)
}

func validateNativeWorkspaceOwnerMembersSchema(app core.App) error {
	if !app.HasTable(workspaceOwnerMembersTable) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
