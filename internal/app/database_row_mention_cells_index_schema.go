package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The text cells that mention a page, a person or a date, kept apart by their
// database and property: a text made a URL, an email or a phone converts
// those cells alone, and its change asks whether there are any
// (database_property_text_mentions_change.go). Asked of the cells
// themselves, that question read every cell of every property of the
// database inside the change's one write, and a database of many rows held
// everyone's saving while it did.

// databaseRowMentionCellsIndex holds a property's text cells that mention
// something: of type text, their spans holding a mention
// (databasePropertyTextMentioned).
const databaseRowMentionCellsIndex = "idx_leafen_database_row_values_mentions"

var databaseRowMentionCellsIndexSQL = []string{
	"CREATE INDEX IF NOT EXISTS `" + databaseRowMentionCellsIndex + "` ON `leafen_database_row_values` " +
		"(`owner`, `page_id`, `property_id`) WHERE `type` = '" + graphValueTypeRichText + "' AND `spans` LIKE '%\"mention\"%'",
}

func ensureNativeDatabaseRowMentionCellsIndex(app core.App) error {
	for _, statement := range databaseRowMentionCellsIndexSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeDatabaseRowMentionCellsIndex(app)
}

func validateNativeDatabaseRowMentionCellsIndex(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index'
		AND [[tbl_name]] = 'leafen_database_row_values' AND [[name]] = '` + databaseRowMentionCellsIndex + `'`).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
