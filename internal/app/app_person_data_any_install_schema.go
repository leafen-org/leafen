package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's own data of an app (app_platform_person_data.go) is kept for a
// page plugin's install and for a platform app's place alike
// (platform_app_person_tables.go), whose install is no page plugin's row:
// the table names its install without a reference to the installs' table.
// SQLite keeps a column's references with its table, so the table is made
// again without that one, its rows moved with their row IDs and each value
// as they were — compared before the old table goes, the migration stopping
// if any differs — its index as it was, and what deleting a page plugin's
// install deleted with it deleted by a trigger instead.

const appPersonDataColumns = `[[install_id]],[[tenancy_key]],[[user_id]],[[data_key]],[[page_id]],[[data_source_id]],[[view_id]],[[spec]],[[created]]`

func ensureNativeAppPersonDataAnyInstallSchema(app core.App) error {
	run := func(statements ...string) error {
		for _, statement := range statements {
			if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
				return err
			}
		}
		return nil
	}
	if err := run(
		`CREATE TABLE {{leafen_app_person_data_next}} (
			[[install_id]] TEXT NOT NULL,
			[[tenancy_key]] TEXT NOT NULL,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[data_key]] TEXT NOT NULL,
			[[page_id]] TEXT NOT NULL DEFAULT '',
			[[data_source_id]] TEXT NOT NULL DEFAULT '',
			[[view_id]] TEXT NOT NULL DEFAULT '',
			[[spec]] TEXT NOT NULL DEFAULT '',
			[[created]] INTEGER NOT NULL,
			PRIMARY KEY ([[install_id]], [[tenancy_key]], [[user_id]], [[data_key]])
		)`,
		`INSERT INTO {{leafen_app_person_data_next}} ([[rowid]],`+appPersonDataColumns+`)
			SELECT [[rowid]],`+appPersonDataColumns+` FROM {{leafen_app_person_data}}`,
	); err != nil {
		return err
	}
	moved := struct {
		Old  int64 `db:"old"`
		Next int64 `db:"next"`
		Same int64 `db:"same"`
	}{}
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM {{leafen_app_person_data}}) AS [[old]],
		(SELECT COUNT(*) FROM {{leafen_app_person_data_next}}) AS [[next]],
		(SELECT COUNT(*) FROM {{leafen_app_person_data}} [[o]] JOIN {{leafen_app_person_data_next}} [[n]] ON [[n]].[[rowid]] = [[o]].[[rowid]]
			AND [[n]].[[install_id]] = [[o]].[[install_id]] AND [[n]].[[tenancy_key]] = [[o]].[[tenancy_key]] AND [[n]].[[user_id]] = [[o]].[[user_id]]
			AND [[n]].[[data_key]] = [[o]].[[data_key]] AND [[n]].[[page_id]] = [[o]].[[page_id]] AND [[n]].[[data_source_id]] = [[o]].[[data_source_id]]
			AND [[n]].[[view_id]] = [[o]].[[view_id]] AND [[n]].[[spec]] = [[o]].[[spec]] AND [[n]].[[created]] = [[o]].[[created]]) AS [[same]]`).
		One(&moved); err != nil {
		return err
	}
	if moved.Next != moved.Old || moved.Same != moved.Old {
		return fmt.Errorf("people's own app data didn't move whole: %d rows, %d moved, %d the same", moved.Old, moved.Next, moved.Same)
	}
	if err := run(
		`DROP TABLE {{leafen_app_person_data}}`,
		`ALTER TABLE {{leafen_app_person_data_next}} RENAME TO {{leafen_app_person_data}}`,
		`CREATE INDEX [[idx_leafen_app_person_data_user]] ON {{leafen_app_person_data}} ([[user_id]])`,
		`CREATE TRIGGER [[leafen_app_person_data_install_delete]] AFTER DELETE ON {{leafen_app_installs}}
			BEGIN DELETE FROM {{leafen_app_person_data}} WHERE [[install_id]] = OLD.[[id]]; END`,
	); err != nil {
		return err
	}
	return validateNativeAppPersonDataAnyInstallSchema(app)
}

func validateNativeAppPersonDataAnyInstallSchema(app core.App) error {
	var definition string
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM sqlite_master WHERE [[type]] = 'table' AND [[name]] = 'leafen_app_person_data'`).
		Row(&definition); err != nil {
		return err
	}
	held := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
		WHERE [[type]] = 'index' AND [[name]] = 'idx_leafen_app_person_data_user' AND [[tbl_name]] = 'leafen_app_person_data'
			OR [[type]] = 'trigger' AND [[name]] = 'leafen_app_person_data_install_delete' AND [[tbl_name]] = 'leafen_app_installs'`).
		Row(&held); err != nil {
		return err
	}
	if strings.Contains(definition, "leafen_app_installs") || !strings.Contains(definition, "ON DELETE CASCADE") || held != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
