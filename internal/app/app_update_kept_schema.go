package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The new versions that come by themselves (internal/appupdate): whether the
// server's administrator turned that off (leafen_app_platform_settings
// auto_update_off, on by default and on every server that had none), and
// what is remembered of each page plugin's updates from one look to the next
// (leafen_app_installs updates; an app on the app platform keeps its own in
// platform.db).

func ensureNativeAppUpdatesKeptSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_app_platform_settings}} ADD COLUMN [[auto_update_off]] INTEGER NOT NULL DEFAULT 0 CHECK ([[auto_update_off]] IN (0, 1))`,
		`ALTER TABLE {{leafen_app_installs}} ADD COLUMN [[updates]] TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAppUpdatesKeptSchema(app)
}

func validateNativeAppUpdatesKeptSchema(app core.App) error {
	for table, column := range map[string]string{"leafen_app_platform_settings": "auto_update_off", "leafen_app_installs": "updates"} {
		var count int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info({:table}) WHERE [[name]] = {:column} AND [[notnull]] = 1`).
			Bind(dbx.Params{"table": table, "column": column}).Row(&count); err != nil {
			return err
		}
		if count != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " has no " + column)
		}
	}
	return nil
}
