package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1016: a document a page shows in an embed — a Word or
// PowerPoint file dropped on a page draws its preview there — is a
// document as one in a file or PDF block is (workspaceDocumentHolders): the
// documents list names its kind and search reads its words. The documents'
// own index walked file and PDF blocks alone; it is made again over the
// embeds too, under a name of its own, as SQLite uses a partial index only
// for a read that says its condition as it is written. The pages whose
// embeds hold a document already read are indexed for search again, the
// indexer taking them a window at a time as any change
// (workspace_search_indexer.go).

const (
	nativeWorkspaceDocumentHoldersVersion = 1016
	nativeWorkspaceDocumentHoldersName    = "native_workspace_document_holders"
	// workspaceDocumentsRetiredIndex walked file and PDF blocks alone.
	workspaceDocumentsRetiredIndex = "idx_leafen_blocks_workspace_documents"
	workspaceDocumentsIndex        = "idx_leafen_blocks_workspace_document_holders"
)

var workspaceDocumentsIndexSQL = "CREATE INDEX IF NOT EXISTS `" + workspaceDocumentsIndex + "` ON `leafen_blocks` " +
	"(`workspace_id`, `updated`, `id`) WHERE `type` IN ('" + strings.Join(workspaceDocumentHolders, "', '") + "')"

func ensureNativeWorkspaceDocumentHoldersIndex(app core.App) error {
	if _, err := app.DB().NewQuery("DROP INDEX IF EXISTS `" + workspaceDocumentsRetiredIndex + "`").Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(workspaceDocumentsIndexSQL).Execute(); err != nil {
		return err
	}
	return validateNativeWorkspaceDocumentHoldersIndex(app)
}

func validateNativeWorkspaceDocumentHoldersIndex(app core.App) error {
	var made, retired int
	if err := app.DB().NewQuery(`SELECT
			(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[tbl_name]] = 'leafen_blocks' AND [[name]] = {:made}),
			(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = {:retired})`).
		Bind(dbx.Params{"made": workspaceDocumentsIndex, "retired": workspaceDocumentsRetiredIndex}).Row(&made, &retired); err != nil {
		return err
	}
	if made != 1 || retired != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	for _, table := range []string{"leafen_search_pages", "leafen_search_dirty", "leafen_file_text_extracts", "leafen_file_references"} {
		if !app.HasTable(table) {
			return fmt.Errorf("workspace document holders: the table %s is missing", table)
		}
	}
	return nil
}

// requeueSearchEmbeddedDocuments is the migration's content: the pages
// whose embeds hold a document whose words were read, found from the words
// by the file's references (product_file_reference_schema.go), each kept
// for search already.
func requeueSearchEmbeddedDocuments(app core.App) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE [[entry]].[[page_id]] IN (
			SELECT [[block]].[[page_id]] FROM {{leafen_file_text_extracts}} [[text]]
			CROSS JOIN {{leafen_file_references}} [[reference]] INDEXED BY [[idx_leafen_file_references_file]]
				ON [[reference]].[[file_id]] = [[text]].[[file_id]] AND [[reference]].[[owner_kind]] = {:block}
			CROSS JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[reference]].[[owner_id]]
			WHERE ([[text]].[[status]] = 'done' OR [[text]].[[partial]] != '') AND [[block]].[[type]] = {:embed}
				AND json_valid([[block]].[[content]]) AND json_extract([[block]].[[content]], '$.fileId') = [[text]].[[file_id]])
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "block": productFileReferenceOwnerBlock, "embed": graphBlockTypeEmbed}).Execute()
	return err
}
