package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 919 keeps the shares of a database in a page apart from its
// page's (database_share_access.go): a person, a group of theirs or their
// email given a role on that database alone, as Notion's inline database is
// shared on its own. They hold for the database while it is in the page it
// was shared in: a share names that page, and the page's deletion for good,
// or the database moving to another page, ends it (the page's own shares end
// with a move to another workspace the same way). A database taken out of the
// page to the trash keeps them for its return. A request for access names the
// database it asks for (container_id), whose own share approving it gives.

const databaseSharesTable = "leafen_database_shares"

func ensureNativeDatabaseSharesSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{leafen_database_shares}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[page_id]] TEXT NOT NULL REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			[[container_id]] TEXT NOT NULL CHECK ([[container_id]] <> ''),
			[[principal_type]] TEXT NOT NULL CHECK ([[principal_type]] IN ('user','email','group')),
			[[principal_id]] TEXT NOT NULL CHECK ([[principal_id]] <> ''),
			[[role]] TEXT NOT NULL CHECK ([[role]] IN ('view','comment','edit','full_access')),
			[[created_by]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
			[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] >= [[created_at]]),
			UNIQUE ([[container_id]], [[principal_type]], [[principal_id]])
		)`,
		`CREATE INDEX [[idx_leafen_database_shares_actor]] ON {{leafen_database_shares}}
			([[workspace_id]], [[principal_type]], [[principal_id]], [[container_id]], [[role]])`,
		`CREATE INDEX [[idx_leafen_database_shares_page]] ON {{leafen_database_shares}} ([[page_id]], [[container_id]])`,
		`CREATE INDEX [[idx_leafen_database_shares_email]] ON {{leafen_database_shares}}
			(lower(trim([[principal_id]]))) WHERE [[principal_type]] = 'email'`,
		`CREATE INDEX [[idx_leafen_database_shares_created_by]] ON {{leafen_database_shares}} ([[created_by]])`,
		`CREATE INDEX [[idx_leafen_database_shares_principal]] ON {{leafen_database_shares}} ([[principal_id]])`,
		`ALTER TABLE {{leafen_access_requests}} ADD COLUMN [[container_id]] TEXT NOT NULL DEFAULT ''`,
	}
	// Who may read what changes with them, as with a page's shares.
	for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
		row := "NEW"
		if event == "DELETE" {
			row = "OLD"
		}
		statements = append(statements,
			`CREATE TRIGGER [[leafen_access_revision_leafen_database_shares_`+event+`]] AFTER `+event+` ON {{leafen_database_shares}}
			BEGIN UPDATE {{leafen_access_revision}} SET [[revision]] = [[revision]] + 1 WHERE [[singleton]] = 'access'; END`,
			`CREATE TRIGGER [[leafen_database_share_revision_`+event+`]] AFTER `+event+` ON {{leafen_database_shares}}
			BEGIN UPDATE {{leafen_workspace_content_revisions}} SET [[revision]] = [[revision]] + 1
				WHERE [[workspace_id]] = `+row+`.[[workspace_id]]; END`,
		)
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, databaseSharesTable); err != nil {
		return err
	}
	return validateNativeDatabaseSharesSchema(app)
}

func validateNativeDatabaseSharesSchema(app core.App) error {
	var columns, indexes, triggers, requests int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_database_shares') WHERE [[notnull]] = 1
		AND [[name]] IN ('id','workspace_id','page_id','container_id','principal_type','principal_id','role','created_by','created_at','updated_at')`).
		Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] IN (
		'idx_leafen_database_shares_actor','idx_leafen_database_shares_page','idx_leafen_database_shares_email',
		'idx_leafen_database_shares_created_by','idx_leafen_database_shares_principal')`).Row(&indexes); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[tbl_name]] = 'leafen_database_shares'
		AND ([[name]] LIKE 'leafen_access_revision_leafen_database_shares_%' OR [[name]] LIKE 'leafen_database_share_revision_%')`).
		Row(&triggers); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_access_requests')
		WHERE [[name]] = 'container_id' AND [[notnull]] = 1`).Row(&requests); err != nil {
		return err
	}
	if columns != 10 || indexes != 5 || triggers != 6 || requests != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
