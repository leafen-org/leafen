package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 994 walks a workspace's blocks that hold a file latest first:
// the list of the files a person can read (workspace_documents_filter.go)
// reads every kind of them, pictures, films and sounds too, one batch at a
// time from where the last one ended. The documents' own index holds the
// blocks that list a document alone (workspace_document_holders_schema.go),
// pictures, films and sounds left out; without this one a list of every
// kind read all the workspace's blocks for each batch.

// workspaceFileHolders are the blocks that hold a file, as the index keeps
// them; the list's read names them in this same order, as SQLite uses a
// partial index only for a read that says its condition as it is written.
var workspaceFileHolders = []string{graphBlockTypeFile, graphBlockTypePDF, graphBlockTypeImage, graphBlockTypeVideo,
	graphBlockTypeAudio, graphBlockTypeEmbed}

const workspaceFileBlocksIndex = "idx_leafen_blocks_workspace_files"

var workspaceFileBlocksIndexSQL = "CREATE INDEX IF NOT EXISTS `" + workspaceFileBlocksIndex + "` ON `leafen_blocks` " +
	"(`workspace_id`, `updated`, `id`) WHERE `type` IN ('" + strings.Join(workspaceFileHolders, "', '") + "')"

func ensureNativeWorkspaceFileBlocksIndex(app core.App) error {
	if _, err := app.DB().NewQuery(workspaceFileBlocksIndexSQL).Execute(); err != nil {
		return err
	}
	return validateNativeWorkspaceFileBlocksIndex(app)
}

func validateNativeWorkspaceFileBlocksIndex(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[tbl_name]] = 'leafen_blocks'
		AND [[name]] = '` + workspaceFileBlocksIndex + `'`).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
