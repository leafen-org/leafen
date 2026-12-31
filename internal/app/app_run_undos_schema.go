package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app's run answered, for the undo its app declares, and which runs
// were taken back (app_run_undos.go), in every build: a server without apps
// keeps the data it has, and a page's history takes back what runs changed.
//
//   - undo_output is what a run of an action with an undo answered, given to
//     no one but that undo; NULL on a run from before answers were kept,
//     whose undo gets what it always got.
//   - A line of leafen_app_run_undos is a run taken back: on a page, by a
//     revert there from the version version_id, or — page_id '' — by its
//     app's own undo, the run undo_run_id.
//
// Both go with the run they are of.

const appRunUndosTable = "leafen_app_run_undos"

func ensureNativeAppRunUndosSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_app_runs}} ADD COLUMN [[undo_output]] TEXT`,
		`CREATE TABLE {{leafen_app_run_undos}} (
			[[run_id]] TEXT NOT NULL REFERENCES {{leafen_app_runs}} ([[id]]) ON DELETE CASCADE,
			[[page_id]] TEXT NOT NULL DEFAULT '',
			[[version_id]] TEXT NOT NULL DEFAULT '',
			[[undo_run_id]] TEXT NOT NULL DEFAULT '',
			[[created_at]] INTEGER NOT NULL,
			PRIMARY KEY ([[run_id]], [[page_id]], [[version_id]])
		) WITHOUT ROWID`,
		`CREATE INDEX [[idx_leafen_app_run_undos_undo]] ON {{leafen_app_run_undos}} ([[undo_run_id]])`,
		// The runs people took back on a page until now, whoever did: a
		// revert's receipt names the version it took back from. The version
		// that made the page isn't one, as the page itself stays.
		`INSERT INTO {{leafen_app_run_undos}} ([[run_id]], [[page_id]], [[version_id]], [[created_at]])
			SELECT [[made]].[[run_id]], [[made]].[[page_id]], [[made]].[[version_id]], MIN([[receipt]].[[created_at]])
			FROM {{leafen_app_run_versions}} AS [[made]]
			JOIN {{leafen_page_history_restore_receipts}} AS [[receipt]] ON [[receipt]].[[page_id]] = [[made]].[[page_id]]
				AND [[receipt]].[[restored_version_id]] = [[made]].[[version_id]] AND [[receipt]].[[request_hash]] LIKE 'revert:%'
			JOIN {{leafen_page_history_versions}} AS [[version]] ON [[version]].[[id]] = [[made]].[[version_id]]
			WHERE [[version]].[[source]] != 'baseline'
			GROUP BY [[made]].[[run_id]], [[made]].[[page_id]], [[made]].[[version_id]]`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAppRunUndosSchema(app)
}

func validateNativeAppRunUndosSchema(app core.App) error {
	var parts int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info('leafen_app_runs') WHERE [[name]] = 'undo_output')
		+ (SELECT COUNT(*) FROM pragma_table_info('leafen_app_run_undos') WHERE [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] = 'idx_leafen_app_run_undos_undo')`).Row(&parts); err != nil {
		return err
	}
	if parts != 7 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
