package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A closed network's catalog keeps each package its bundle brought as parts
// of a few megabytes (app_platform_catalog_package_parts.go): the package's
// own row holds the first, and the rest follow here, each a row of its own,
// so a package of hundreds of megabytes is written and read a part at a time,
// never whole in memory, as one value of a row must be. A package kept
// before is whole in its own row, with no parts. In every build: a server
// without apps keeps the table its data has.

const appCatalogPackagePartsTable = "leafen_app_catalog_package_parts"

var appCatalogPackagePartsSchema = `CREATE TABLE IF NOT EXISTS {{leafen_app_catalog_package_parts}} (
		[[catalog_id]] TEXT NOT NULL,
		[[sha256]] TEXT NOT NULL,
		[[part]] INTEGER NOT NULL,
		[[data]] BLOB NOT NULL,
		PRIMARY KEY ([[catalog_id]], [[sha256]], [[part]]),
		FOREIGN KEY ([[catalog_id]], [[sha256]]) REFERENCES {{leafen_app_catalog_packages}} ([[catalog_id]], [[sha256]]) ON DELETE CASCADE
	)`

func ensureNativeAppCatalogPackagePartsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(appCatalogPackagePartsSchema).Execute(); err != nil {
		return err
	}
	return validateNativeAppCatalogPackagePartsSchema(app)
}

func validateNativeAppCatalogPackagePartsSchema(app core.App) error {
	var columns, keys, cascades int
	if err := app.DB().NewQuery(`SELECT COUNT(*), COALESCE(SUM([[pk]] > 0), 0) FROM pragma_table_info({:table})
		WHERE [[name]] IN ('catalog_id', 'sha256', 'part', 'data') AND [[notnull]] = 1`).
		Bind(dbx.Params{"table": appCatalogPackagePartsTable}).Row(&columns, &keys); err != nil {
		return err
	}
	// Its parts go with their package: one foreign key of two columns.
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_foreign_key_list({:table})
		WHERE [[table]] = 'leafen_app_catalog_packages' AND [[on_delete]] = 'CASCADE'`).
		Bind(dbx.Params{"table": appCatalogPackagePartsTable}).Row(&cascades); err != nil {
		return err
	}
	if columns != 4 || keys != 3 || cascades != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": a catalog's packages aren't kept in parts")
	}
	return nil
}
