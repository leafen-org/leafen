package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The apps of the platform layer (internal/platform) an organization turned
// off in its pages, by the app's id, one row each (organization_platform_apps.go):
// the platform keeps who on the server may use an app, and the organization
// keeps only this. In every build: a server without apps keeps the table its
// data has.

func ensureNativePlatformAppsOffSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE IF NOT EXISTS {{leafen_platform_apps_off}} (
		[[tenancy_key]] TEXT NOT NULL,
		[[app_id]] TEXT NOT NULL,
		[[updated_by]] TEXT NOT NULL,
		[[updated_at]] INTEGER NOT NULL,
		PRIMARY KEY ([[tenancy_key]], [[app_id]])
	)`).Execute(); err != nil {
		return err
	}
	return validateNativePlatformAppsOffSchema(app)
}

func validateNativePlatformAppsOffSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_platform_apps_off')
		WHERE [[name]] IN ('tenancy_key', 'app_id', 'updated_by', 'updated_at') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 4 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// platformAppsOff is the ids of the platform's apps a tenancy turned off, in order.
func platformAppsOff(app core.App, tenancy string) ([]string, error) {
	off := []string{}
	err := app.DB().NewQuery(`SELECT [[app_id]] FROM {{leafen_platform_apps_off}} WHERE [[tenancy_key]] = {:tenancy} ORDER BY [[app_id]]`).
		Bind(dbx.Params{"tenancy": tenancy}).Column(&off)
	return off, err
}
