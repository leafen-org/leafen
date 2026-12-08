package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 928 keeps a person's visits to the databases they opened alone
// from a page's body (database_visits.go), apart from their page visits,
// whose rows name a page: a database held in a page is no page. A visit
// names its database's container, and goes with it when the database is
// deleted for good, its page's deletion for good and its workspace's
// included (both delete the container); a database moved to another page or
// workspace keeps its visits, read where it is.

const databaseVisitsTable = "leafen_database_visits"

func ensureNativeDatabaseVisitsSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{leafen_database_visits}} (
			[[owner_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[container_id]] TEXT NOT NULL REFERENCES {{leafen_database_containers}} ([[id]]) ON DELETE CASCADE,
			[[visited_at]] INTEGER NOT NULL CHECK ([[visited_at]] >= 0),
			PRIMARY KEY ([[owner_id]], [[container_id]])
		)`,
		`CREATE INDEX [[idx_leafen_database_visits_recent]] ON {{leafen_database_visits}} ([[owner_id]], [[visited_at]] DESC)`,
		`CREATE INDEX [[idx_leafen_database_visits_container]] ON {{leafen_database_visits}} ([[container_id]])`,
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, databaseVisitsTable); err != nil {
		return err
	}
	return validateNativeDatabaseVisitsSchema(app)
}

func validateNativeDatabaseVisitsSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_database_visits') WHERE [[notnull]] = 1
		AND [[name]] IN ('owner_id','container_id','visited_at')`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] IN (
		'idx_leafen_database_visits_recent','idx_leafen_database_visits_container')`).Row(&indexes); err != nil {
		return err
	}
	if columns != 3 || indexes != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
