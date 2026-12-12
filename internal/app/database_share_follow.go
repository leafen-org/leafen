package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's own shares — given, changed or taken back from its share
// window, or given by a request's approval, the two roads every change of
// them takes (applyDatabaseShare, grantDatabaseShare) — change who sees what
// as a page's shares do, and are followed the same way: everyone's open
// screens in its workspace hear that sharing there changed
// (page_sharing_follow.go), and the sidebar's change feed keeps it as a
// change of the whole list (page_list_changes_schema.go), as a page's
// share's triggers keep theirs, so a screen following the list reads it
// whole again. The person it was taken from loses the database from their
// sidebar's Shared section within about a second, and an open inbox of
// theirs keeps its notices closed (notification_inbox_closed.go)
// (2026-12-10: their screen stayed as it was until it was read again).

// noteDatabaseSharesChanged records, in the change it is part of, that a
// database's own shares in a workspace changed.
func noteDatabaseSharesChanged(app core.App, workspaceID string) error {
	notePageSharingChangedAfterCommit(app, workspaceID)
	params := dbx.Params{"workspaceId": workspaceID}
	for _, statement := range []string{
		`UPDATE {{leafen_page_list_change_sequence}} SET [[seq]] = [[seq]] + 1 WHERE [[singleton]] = 'pages'`,
		`INSERT INTO {{leafen_page_list_changes}} ([[workspace_id]], [[page_id]], [[seq]], [[subtree_seq]])
		SELECT [[changed_workspace]].[[id]], '', [[sequence]].[[seq]], 0
		FROM {{leafen_page_list_change_sequence}} [[sequence]]
		JOIN {{leafen_workspaces}} [[changed_workspace]] ON [[changed_workspace]].[[id]] = {:workspaceId}
			AND [[changed_workspace]].[[deletion_job_id]] = ''
		WHERE [[sequence]].[[singleton]] = 'pages'
		ON CONFLICT ([[workspace_id]], [[page_id]]) DO UPDATE SET [[seq]] = excluded.[[seq]]`,
		`UPDATE {{leafen_workspace_content_revisions}} SET [[page_list_revision]] = [[page_list_revision]] + 1
		WHERE [[workspace_id]] = {:workspaceId}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}
