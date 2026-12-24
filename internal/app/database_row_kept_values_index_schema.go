package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1050 keeps the values kept for moved rows by their property too:
// whether any row holds one is asked of each property a move made as the move
// is undone (databasePropertyUse), and a property deleted for good lets its
// own go. Kept by their row's page alone, each asked every kept value of the
// server while every other change waited.

const databaseRowKeptValuesPropertyIndex = "idx_leafen_database_row_kept_values_property"

func ensureNativeDatabaseRowKeptValuesPropertyIndex(app core.App) error {
	if _, err := app.DB().NewQuery("CREATE INDEX IF NOT EXISTS `" + databaseRowKeptValuesPropertyIndex +
		"` ON `leafen_database_row_kept_values` (`property_id`)").Execute(); err != nil {
		return err
	}
	return validateNativeDatabaseRowKeptValuesPropertyIndex(app)
}

func validateNativeDatabaseRowKeptValuesPropertyIndex(app core.App) error {
	var found int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index'
		AND [[tbl_name]] = 'leafen_database_row_kept_values' AND [[name]] = '` + databaseRowKeptValuesPropertyIndex + `'`).Row(&found); err != nil {
		return err
	}
	if found != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + databaseRowKeptValuesPropertyIndex + " is missing")
	}
	return nil
}
