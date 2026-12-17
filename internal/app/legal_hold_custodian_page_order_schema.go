package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 959: what a person made or edited, read page by page. A legal hold on a
// person keeps each page they made or edited (legal_hold_custodian_pages.go),
// and its reads ask which pages those are: whether this one is, and the
// next window of them in page order. The blocks the person made or last
// edited were indexed by workspace, person and block, so a page's answer
// read every block on it and a window read every block the person had
// written and sorted their pages; their kept edits likewise. Each index now
// keys the page after the person, so one page is one lookup and a window
// reads the person's blocks (edits) on its own pages alone, in order. The
// block indexes take the place of the two that keyed the block, which only
// these reads named; the kept edits get theirs beside the window of a
// person's edits by time.

const (
	nativeLegalHoldCustodianPageOrderVersion = 959
	nativeLegalHoldCustodianPageOrderName    = "native_legal_hold_custodian_page_order"
)

var legalHoldCustodianPageOrderIndexes = []struct{ retired, made, create string }{
	{"idx_leafen_blocks_workspace_created_by_id", "idx_leafen_blocks_workspace_created_by_page",
		`CREATE INDEX IF NOT EXISTS [[idx_leafen_blocks_workspace_created_by_page]]
			ON {{leafen_blocks}} ([[workspace_id]], [[created_by]], [[page_id]])`},
	{"idx_leafen_blocks_workspace_last_edited_by_id", "idx_leafen_blocks_workspace_last_edited_by_page",
		`CREATE INDEX IF NOT EXISTS [[idx_leafen_blocks_workspace_last_edited_by_page]]
			ON {{leafen_blocks}} ([[workspace_id]], [[last_edited_by]], [[page_id]])`},
	{"", "idx_leafen_page_interactions_member_pages",
		`CREATE INDEX IF NOT EXISTS [[idx_leafen_page_interactions_member_pages]]
			ON {{leafen_page_interactions}} ([[workspace_id]], [[user_id]], [[interaction_type]], [[page_id]], [[occurred_at]])`},
}

func ensureNativeLegalHoldCustodianPageOrderSchema(app core.App) error {
	for _, index := range legalHoldCustodianPageOrderIndexes {
		if index.retired != "" {
			if _, err := app.DB().NewQuery(`DROP INDEX IF EXISTS [[` + index.retired + `]]`).Execute(); err != nil {
				return err
			}
		}
		if _, err := app.DB().NewQuery(index.create).Execute(); err != nil {
			return err
		}
	}
	return validateNativeLegalHoldCustodianPageOrderSchema(app)
}

func validateNativeLegalHoldCustodianPageOrderSchema(app core.App) error {
	for _, index := range legalHoldCustodianPageOrderIndexes {
		var made, retired int
		if err := app.DB().NewQuery(`SELECT
				(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = {:made}),
				(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = {:retired})`).
			Bind(dbx.Params{"made": index.made, "retired": index.retired}).Row(&made, &retired); err != nil {
			return err
		}
		if made != 1 || retired != 0 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
