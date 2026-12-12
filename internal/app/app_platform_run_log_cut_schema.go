package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether a run's log was cut at its limit (app_platform_run_log.go), kept
// with the run, in every build: a server without apps keeps the column its
// data has.

const appRunLogCutSQL = `ALTER TABLE {{leafen_app_runs}} ADD COLUMN [[log_cut]] INTEGER NOT NULL DEFAULT 0 CHECK ([[log_cut]] IN (0, 1))`

func ensureNativeAppRunLogCutSchema(app core.App) error {
	if _, err := app.DB().NewQuery(appRunLogCutSQL).Execute(); err != nil {
		return err
	}
	return validateNativeAppRunLogCutSchema(app)
}

func validateNativeAppRunLogCutSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_app_runs')
		WHERE [[name]] = 'log_cut' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
