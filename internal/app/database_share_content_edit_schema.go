package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's own share may give content edit (database_share_access.go):
// its shares' table takes 'content_edit' as a role. SQLite keeps a column's
// check with its table, so the table is made again with the wider check, its
// rows, their row IDs (the instance export's tracking reads rows by them),
// indexes and triggers as they were.

const databaseShareColumns = `[[id]],[[workspace_id]],[[page_id]],[[container_id]],[[principal_type]],[[principal_id]],[[role]],
	[[created_by]],[[created_at]],[[updated_at]]`

func ensureNativeDatabaseShareContentEditSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{leafen_database_shares_next}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[page_id]] TEXT NOT NULL REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			[[container_id]] TEXT NOT NULL CHECK ([[container_id]] <> ''),
			[[principal_type]] TEXT NOT NULL CHECK ([[principal_type]] IN ('user','email','group')),
			[[principal_id]] TEXT NOT NULL CHECK ([[principal_id]] <> ''),
			[[role]] TEXT NOT NULL CHECK ([[role]] IN ('view','comment','content_edit','edit','full_access')),
			[[created_by]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
			[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] >= [[created_at]]),
			UNIQUE ([[container_id]], [[principal_type]], [[principal_id]])
		)`,
		`INSERT INTO {{leafen_database_shares_next}} ([[rowid]],` + databaseShareColumns + `)
			SELECT [[rowid]],` + databaseShareColumns + ` FROM {{leafen_database_shares}}`,
		`DROP TABLE {{leafen_database_shares}}`,
		`ALTER TABLE {{leafen_database_shares_next}} RENAME TO {{leafen_database_shares}}`,
		`CREATE INDEX [[idx_leafen_database_shares_actor]] ON {{leafen_database_shares}}
			([[workspace_id]], [[principal_type]], [[principal_id]], [[container_id]], [[role]])`,
		`CREATE INDEX [[idx_leafen_database_shares_page]] ON {{leafen_database_shares}} ([[page_id]], [[container_id]])`,
		`CREATE INDEX [[idx_leafen_database_shares_email]] ON {{leafen_database_shares}}
			(lower(trim([[principal_id]]))) WHERE [[principal_type]] = 'email'`,
		`CREATE INDEX [[idx_leafen_database_shares_created_by]] ON {{leafen_database_shares}} ([[created_by]])`,
		`CREATE INDEX [[idx_leafen_database_shares_principal]] ON {{leafen_database_shares}} ([[principal_id]])`,
	}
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
	return validateNativeDatabaseShareContentEditSchema(app)
}

func validateNativeDatabaseShareContentEditSchema(app core.App) error {
	var definition string
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM sqlite_master WHERE [[type]] = 'table' AND [[name]] = 'leafen_database_shares'`).
		Row(&definition); err != nil {
		return err
	}
	if !strings.Contains(definition, "'content_edit'") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return validateNativeDatabaseSharesSchema(app)
}
