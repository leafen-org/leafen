package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func validateWorkspaceDeletionTerminalResidue(app core.App, workspaceID string) error {
	queries := make([]string, 0, len(workspaceDeletionDirectAuthorities)-2)
	for _, authority := range workspaceDeletionDirectAuthorities {
		if authority.Disposition == workspaceDeletionAuthorityAudit ||
			authority.Disposition == workspaceDeletionAuthorityReceipt ||
			authority.Disposition == workspaceDeletionAuthorityProjection || !retiredAreaTableHeld(app, authority.Table) {
			continue
		}
		queries = append(queries, "SELECT COUNT(*) AS [[count]] FROM "+workspaceDeletionRowsSQL(authority.Table, authority.Key))
	}
	var residue int
	query := "SELECT COALESCE(SUM([[count]]), 0) FROM (" + strings.Join(queries, " UNION ALL ") + ")"
	if err := app.DB().NewQuery(query).Bind(map[string]any{"workspaceId": workspaceID}).Row(&residue); err != nil {
		return err
	}
	if residue != 0 {
		return errWorkspaceDeleteUnavailable
	}
	return nil
}
