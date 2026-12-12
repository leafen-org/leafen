package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 931 marks a type change undone by an undo (undone_by_undo), apart
// from one changed back by hand: a later return to the type it made passes
// over an undo with what it undid, where a change back by
// hand is still the one returned to (markDatabasePropertyConversionReturn).
// 0 for every change before it.

func ensureNativePropertyConversionUndoneByUndoSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_database_property_conversions}}
		ADD COLUMN [[undone_by_undo]] INTEGER NOT NULL DEFAULT 0 CHECK ([[undone_by_undo]] IN (0, 1))`).Execute(); err != nil {
		return err
	}
	return validateNativePropertyConversionUndoneByUndoSchema(app)
}

func validateNativePropertyConversionUndoneByUndoSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_database_property_conversions')
		WHERE [[name]] = 'undone_by_undo' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
