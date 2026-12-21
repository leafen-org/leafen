package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1009 lets a draft's leaving read the tables that may hold
// something put in it by the page alone (pageDraftUntouched): a file upload,
// a page invite mail, a view link and an app's data, shared or a person's,
// name the page they belong to but had no index on it, so each leaving read
// every row of them, holding the server's one writer meanwhile. Each index
// keeps the rows naming a page alone; SQLite uses such an index only for a
// read that says its condition as it is written, which the leaving's does.

// pageDraftHoldingIndexes are the indexes by table, each on its page column.
var pageDraftHoldingIndexes = [][2]string{
	{"leafen_file_uploads", "idx_leafen_file_uploads_page"},
	{"leafen_page_invite_emails", "idx_leafen_page_invite_emails_page"},
	{"leafen_view_links", "idx_leafen_view_links_page"},
	{"leafen_app_data", "idx_leafen_app_data_page"},
	{"leafen_app_person_data", "idx_leafen_app_person_data_page"},
}

func ensureNativePageDraftHoldingsIndex(app core.App) error {
	for _, index := range pageDraftHoldingIndexes {
		if _, err := app.DB().NewQuery("CREATE INDEX IF NOT EXISTS `" + index[1] + "` ON `" + index[0] +
			"` (`page_id`) WHERE `page_id` != ''").Execute(); err != nil {
			return err
		}
	}
	return validateNativePageDraftHoldingsIndex(app)
}

func validateNativePageDraftHoldingsIndex(app core.App) error {
	for _, index := range pageDraftHoldingIndexes {
		var found int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[tbl_name]] = '` + index[0] +
			`' AND [[name]] = '` + index[1] + `'`).Row(&found); err != nil {
			return err
		}
		if found != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + index[1] + " is missing")
		}
	}
	return nil
}
