package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's history keeps each of its blocks' spans under the page: the key
// is the page, the block and when the span began. A block asked for by its id
// alone — one its page's editor took away, which the Notion-compatible API
// still answers (notion_block_taken_away.go) — is found by this index on the
// block, where finding it by its workspace read every span the workspace's
// history held, for each such read and each block never there.
const pageHistoryBlockSpansBlockIndex = "idx_leafen_page_history_block_spans_block"

func ensureNativePageHistoryBlockSpansBlockSchema(app core.App) error {
	if _, err := app.DB().NewQuery("CREATE INDEX IF NOT EXISTS `" + pageHistoryBlockSpansBlockIndex + "` ON `" +
		pageHistoryBlockSpansTable + "` (`block_id`, `valid_from`)").Execute(); err != nil {
		return err
	}
	return validateNativePageHistoryBlockSpansBlockSchema(app)
}

func validateNativePageHistoryBlockSpansBlockSchema(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
		WHERE [[type]] = 'index' AND [[tbl_name]] = {:table} AND [[name]] = {:name}`).
		Bind(dbx.Params{"table": pageHistoryBlockSpansTable, "name": pageHistoryBlockSpansBlockIndex}).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
