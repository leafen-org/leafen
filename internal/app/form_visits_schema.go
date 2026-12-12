package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 954 keeps a person's visits to the forms they open (form_visits.go),
// apart from their page visits, whose rows name a page: a form is a view of a
// database. A visit names the form's view and goes with it when the view is
// deleted, its database's or page's deletion for good and its workspace's
// included (each deletes the view); a form moved with its database keeps its
// visits, read where it is.

const formVisitsTable = "leafen_form_visits"

func ensureNativeFormVisitsSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{leafen_form_visits}} (
			[[owner_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[view_id]] TEXT NOT NULL REFERENCES {{leafen_database_views}} ([[id]]) ON DELETE CASCADE,
			[[visited_at]] INTEGER NOT NULL CHECK ([[visited_at]] >= 0),
			PRIMARY KEY ([[owner_id]], [[view_id]])
		)`,
		`CREATE INDEX [[idx_leafen_form_visits_recent]] ON {{leafen_form_visits}} ([[owner_id]], [[visited_at]] DESC)`,
		`CREATE INDEX [[idx_leafen_form_visits_view]] ON {{leafen_form_visits}} ([[view_id]])`,
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, formVisitsTable); err != nil {
		return err
	}
	return validateNativeFormVisitsSchema(app)
}

func validateNativeFormVisitsSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_form_visits') WHERE [[notnull]] = 1
		AND [[name]] IN ('owner_id','view_id','visited_at')`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] IN (
		'idx_leafen_form_visits_recent','idx_leafen_form_visits_view')`).Row(&indexes); err != nil {
		return err
	}
	if columns != 3 || indexes != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
