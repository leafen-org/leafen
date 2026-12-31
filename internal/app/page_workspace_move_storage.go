package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a file takes of its organization's storage is kept by the file's ID
// under its workspace (organization_storage_quota.go), and goes with the file
// to the workspace it moved to. Left in the old one, it was deleted with
// it: the file could then not be deleted, nor its new workspace, and its
// bytes were counted for good (2026-12-30).

// movePageWorkspaceMoveStorage takes it over as the move ends, with the bytes
// counted for the other organization where the two workspaces' differ.
func movePageWorkspaceMoveStorage(app core.App, move storedPageWorkspaceMove, now int64) error {
	direction, err := pageWorkspaceMoveDirections(app, move, false)
	if err != nil {
		return err
	}
	source, err := findRecordRemembered(app, workspacesCollection, move.SourceWorkspaceID)
	if err != nil {
		return err
	}
	moved := `[[workspace_id]] = {:from} AND [[reservation_id]] IN ` + pageWorkspaceMoveInBundle(pageWorkspaceMoveItemFile)
	params := dbx.Params{
		"jobId": move.JobID, "from": direction.fromWorkspace, "to": direction.toWorkspace, "now": now,
		"fromOrganization": source.GetString("organization"), "toOrganization": direction.toOrganization,
	}
	statements := []string{}
	if params["fromOrganization"] != params["toOrganization"] {
		bytes := `(SELECT COALESCE(SUM([[bytes]]), 0) FROM {{leafen_organization_storage_reservations}}
			WHERE [[status]] = '` + organizationStorageReservationActive + `' AND [[organization_id]] = {:fromOrganization} AND ` + moved + `)`
		statements = append(statements, `
			UPDATE {{leafen_organization_storage_usage}}
			SET [[reserved_bytes]] = MAX(0, [[reserved_bytes]] + CASE WHEN [[organization_id]] = {:toOrganization} THEN 1 ELSE -1 END * `+bytes+`),
				[[version]] = [[version]] + 1, [[updated_at]] = {:now}
			WHERE [[organization_id]] IN ({:fromOrganization}, {:toOrganization})`,
			// One counted for the first time now is counted again from its start.
			`DELETE FROM {{leafen_organization_storage_reconciliation}} WHERE [[organization_id]] IN ({:fromOrganization}, {:toOrganization})`)
	}
	statements = append(statements, `
		UPDATE {{leafen_organization_storage_reservations}}
		SET [[workspace_id]] = {:to}, [[organization_id]] = {:toOrganization}, [[updated_at]] = {:now}
		WHERE `+moved)
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}
