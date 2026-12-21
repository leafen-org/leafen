package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1006 keeps the order and the hidden places of a person's start
// screen (account_start_screen.go) beside their display preferences.

const nativeAccountStartScreenChecksum = "73ddb94621a4719013da1150abaaecab55a003d9149bf54e8554b09b0a1a67e2"

func ensureNativeAccountStartScreenSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_account_display_preferences}}
		ADD COLUMN [[start_screen]] TEXT NOT NULL DEFAULT '{}'`).Execute(); err != nil {
		return err
	}
	return validateNativeAccountStartScreenSchema(app)
}

func validateNativeAccountStartScreenSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_account_display_preferences')
		WHERE [[name]] = 'start_screen' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
