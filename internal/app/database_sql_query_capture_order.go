package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A SQL query without ORDER BY gives its rows newest first, as rows mode
// gives them: the order its snapshot took them in, a data source's rows as
// its first view keeps them (databaseNaturalOrder). Its snapshot table's key
// is the rows' IDs, which carry no order, and a source's table read by that
// key gave the rows shuffled, a page of LIMIT and OFFSET one shuffle of them.
// Migration 916 keeps the snapshot's rows in the order they were taken in —
// a source's rows by their job and source, in the order SQLite numbered
// them as they came — and a source's table reads them through it
// (databaseSQLSourceTable). A row taken again keeps its first place.
//
// Going back to a build before it needs nothing undone: the index only
// orders, and that build reads the rows by their key as it did.

const databaseSQLQueryRowsCaptureOrderIndex = "idx_leafen_database_sql_query_rows_capture_order"

func ensureNativeSQLQueryRowsCaptureOrderSchema(app core.App) error {
	if _, err := app.DB().NewQuery("CREATE INDEX `" + databaseSQLQueryRowsCaptureOrderIndex + "` ON `" +
		databaseSQLQueryRowsTable + "` (`job_id`, `source_ordinal`)").Execute(); err != nil {
		return err
	}
	return validateNativeSQLQueryRowsCaptureOrderSchema(app)
}

func validateNativeSQLQueryRowsCaptureOrderSchema(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
		WHERE [[type]] = 'index' AND [[tbl_name]] = '` + databaseSQLQueryRowsTable + `'
			AND [[name]] = '` + databaseSQLQueryRowsCaptureOrderIndex + `'`).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
