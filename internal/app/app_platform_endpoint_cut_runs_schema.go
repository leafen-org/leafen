package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the endpoint requests an app's record of runs no longer holds one by
// one add up to, by the hour (app_platform_run_log_retention.go): how many
// ran, how many of them failed, how long they took and the calls they made.
// In every build: a server without apps keeps the columns its data has, and
// a build from before them reads and writes the hour's other counts as it did.

const nativeAppEndpointCutRunsChecksum = "20997e42a7ed7fc7497657bc88225f5eb0999a587eb9053586a5abd92dbfb5d8"

var appEndpointCutRunColumns = []string{"cut_runs", "cut_failures", "cut_run_ms", "cut_host_calls"}

func ensureNativeAppEndpointCutRunsSchema(app core.App) error {
	for _, column := range appEndpointCutRunColumns {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_app_endpoint_usage}} ADD COLUMN [[` + column + `]] INTEGER NOT NULL DEFAULT 0`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAppEndpointCutRunsSchema(app)
}

func validateNativeAppEndpointCutRunsSchema(app core.App) error {
	for _, column := range appEndpointCutRunColumns {
		var columns int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_app_endpoint_usage')
			WHERE [[name]] = '` + column + `' AND [[notnull]] = 1 AND [[dflt_value]] = '0'`).Row(&columns); err != nil {
			return err
		}
		if columns != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
