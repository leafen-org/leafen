package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 969 finds a batch's kept block places by the page each was of
// (workspace_import_batch_subpage_place.go): read by job alone, each page a
// batch chosen again made anew read every place its job kept, twice, inside
// the write — a batch of thousands of places held the one write connection
// longer for each page it made.

var workspaceImportBatchPlaceIndexSQL = []string{
	"CREATE INDEX IF NOT EXISTS `idx_leafen_workspace_import_batch_unlinked_target` ON `leafen_workspace_import_batch_unlinked` " +
		"(`job_id`, json_extract(`record_json`, '$.place'), json_extract(`record_json`, '$.target'))",
}

func ensureNativeWorkspaceImportBatchPlaceIndex(app core.App) error {
	for _, statement := range workspaceImportBatchPlaceIndexSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeWorkspaceImportBatchPlaceIndex(app)
}

func validateNativeWorkspaceImportBatchPlaceIndex(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[tbl_name]] = 'leafen_workspace_import_batch_unlinked'
		AND [[name]] = 'idx_leafen_workspace_import_batch_unlinked_target'`).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
