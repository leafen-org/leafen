package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 980 finds a batch's items by where they stand in it: the pages a
// batch's place could be deleted under are its top items, which each turn of
// its documents reads (workspace_import_batch_place_gone.go). Found by job
// alone, every turn read each item the batch made a page of to keep its few
// top ones — a batch of 3,000 sub-pages chosen again read all of them in
// each of its 375 turns.

var workspaceImportBatchTopItemsIndexSQL = []string{
	"CREATE INDEX IF NOT EXISTS `idx_leafen_workspace_import_batch_items_parent` ON `leafen_workspace_import_batch_items` " +
		"(`job_id`, `parent_position`, `page_ready`)",
}

func ensureNativeWorkspaceImportBatchTopItemsIndex(app core.App) error {
	for _, statement := range workspaceImportBatchTopItemsIndexSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeWorkspaceImportBatchTopItemsIndex(app)
}

func validateNativeWorkspaceImportBatchTopItemsIndex(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[tbl_name]] = 'leafen_workspace_import_batch_items'
		AND [[name]] = 'idx_leafen_workspace_import_batch_items_parent'`).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
