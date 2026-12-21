package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every database item's title by its words, kept by its database: a text
// made a relation takes the rows its words are the titles of
// (databasePropertyConversionRowsNamed), and each turn of its conversion
// asks for the titles of its own cells alone. Asked of the titles
// themselves, each turn read every row's title of the related database: of
// one of 20,000 rows, most of each turn's work, over a minute of turns in
// all.

// databaseRowTitleIndex holds each title cell by its database and its words
// (databaseRowTitleWordsSQL).
const databaseRowTitleIndex = "idx_leafen_database_row_values_title_words"

// databaseRowTitleSpaces are the white space a title's words are read
// without at either end: what strings.TrimSpace takes, Unicode's white space.
const databaseRowTitleSpaces = "char(9, 10, 11, 12, 13, 32, 133, 160, 5760, 8192, 8193, 8194, 8195, 8196, 8197, " +
	"8198, 8199, 8200, 8201, 8202, 8232, 8233, 8239, 8287, 12288)"

// databaseRowTitleWordsSQL is a title cell's words, a SQL expression of its
// stored value: its text without the white space at either end, as
// databaseRowTitleText reads it, and NULL for a title not stored as text.
// The index holds it written so, and a query finds by it written alike.
func databaseRowTitleWordsSQL(value string) string {
	return "trim(CASE WHEN json_valid(" + value + ") THEN CASE WHEN json_type(" + value + ") = 'text' THEN json_extract(" +
		value + ", '$') END END, " + databaseRowTitleSpaces + ")"
}

var databaseRowTitleIndexSQL = []string{
	"CREATE INDEX IF NOT EXISTS `" + databaseRowTitleIndex + "` ON `leafen_database_row_values` " +
		"(`owner`, `page_id`, " + databaseRowTitleWordsSQL("`value`") + ") WHERE `type` = '" + graphValueTypeTitle + "'",
}

func ensureNativeDatabaseRowTitleIndex(app core.App) error {
	for _, statement := range databaseRowTitleIndexSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeDatabaseRowTitleIndex(app)
}

func validateNativeDatabaseRowTitleIndex(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index'
		AND [[tbl_name]] = 'leafen_database_row_values' AND [[name]] = '` + databaseRowTitleIndex + `'`).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
