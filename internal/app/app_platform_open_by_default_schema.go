package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether an installed app is open by default to every organization's
// people (app_platform_grants_store.go), kept with the install in every
// build. An install already there takes 0: each organization keeps the
// choice made for it, closed where none was, so an upgrade opens no app to
// anyone new; an app installed from now on is put in with 1.

const appInstallOpenByDefaultSQL = `ALTER TABLE {{leafen_app_installs}} ADD COLUMN [[open_by_default]] INTEGER NOT NULL DEFAULT 0
	CHECK ([[open_by_default]] IN (0, 1))`

func ensureNativeAppInstallOpenByDefaultSchema(app core.App) error {
	if _, err := app.DB().NewQuery(appInstallOpenByDefaultSQL).Execute(); err != nil {
		return err
	}
	return validateNativeAppInstallOpenByDefaultSchema(app)
}

func validateNativeAppInstallOpenByDefaultSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_app_installs')
		WHERE [[name]] = 'open_by_default' AND [[notnull]] = 1 AND [[dflt_value]] = '0'`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
