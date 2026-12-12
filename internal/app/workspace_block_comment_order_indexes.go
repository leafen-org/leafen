package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's blocks and its comments, each in ID order: the evidence
// export reads them so, a window of them at a time after the last one it
// read, and stops once it has the window. Without these indexes every window
// read every block (comment) the workspace held after it and sorted them to
// keep the first, inside the write it is taken in, so each window took
// longer the more the workspace held and kept every other write waiting
// meanwhile.
var workspaceOrderIndexes = []struct{ name, table string }{
	{"idx_leafen_blocks_workspace_order", "leafen_blocks"},
	{"idx_leafen_comments_workspace_order", commentsTable},
}

func ensureNativeWorkspaceBlockCommentOrderSchema(app core.App) error {
	for _, index := range workspaceOrderIndexes {
		if _, err := app.DB().NewQuery("CREATE INDEX IF NOT EXISTS `" + index.name + "` ON `" +
			index.table + "` (`workspace_id`, `id`)").Execute(); err != nil {
			return err
		}
	}
	return validateNativeWorkspaceBlockCommentOrderSchema(app)
}

func validateNativeWorkspaceBlockCommentOrderSchema(app core.App) error {
	for _, index := range workspaceOrderIndexes {
		var indexes int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
			WHERE [[type]] = 'index' AND [[tbl_name]] = {:table} AND [[name]] = {:name}`).
			Bind(dbx.Params{"table": index.table, "name": index.name}).Row(&indexes); err != nil {
			return err
		}
		if indexes != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
