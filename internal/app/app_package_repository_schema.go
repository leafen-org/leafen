package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1058: where a page plugin's source is on GitHub, owner/name, as the catalog
// or the release its package came from has it (keepAppPackageRepository): a
// problem in the plugin is reported there (bug_report_apps.go). Of the
// packages kept before, "", which is not known: those a catalog here still
// lists are told by its entry.

const nativeAppPackageRepositoryChecksum = "6b7399e5817c07ebe64106c1e6cf6fa232e65797dba518eb7e8cf236921d56e4"

func ensureNativeAppPackageRepositorySchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{` + appPackagesTable + `}} ADD COLUMN [[repository]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativeAppPackageRepositorySchema(app)
}

func validateNativeAppPackageRepositorySchema(app core.App) error {
	var kept int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('` + appPackagesTable + `') WHERE [[name]] = 'repository' AND [[notnull]] = 1`).Row(&kept); err != nil {
		return err
	}
	if kept != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": where a page plugin's source is isn't kept")
	}
	return nil
}
