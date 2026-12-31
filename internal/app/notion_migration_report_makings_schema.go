package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1078 keeps what each migration's report is made of beside it
// (notion_migration_report_makings.go), and goes with the report's page. A
// report an earlier version wrote has none, and is made again only as the
// import is run again: what it said of a closed thing can't be told from what
// it said of an open one.

const (
	nativeNotionMigrationReportMakingsChecksum = "2eb75a2d1a554001c3465efb196fe2224d8c5a77741a9fab52bbfb4711003ec6"
	notionMigrationReportMakingsTable          = "leafen_notion_migration_report_makings"
)

func ensureNativeNotionMigrationReportMakingsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{` + notionMigrationReportMakingsTable + `}} (
			[[migration_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_notion_migrations}} ([[id]]) ON DELETE CASCADE,
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[page_id]] TEXT NOT NULL REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			[[heard]] TEXT NOT NULL DEFAULT '',
			[[makings]] BLOB NOT NULL
		)`,
		`CREATE INDEX [[idx_` + notionMigrationReportMakingsTable + `_workspace]] ON {{` + notionMigrationReportMakingsTable + `}} ([[workspace_id]])`,
		`CREATE INDEX [[idx_` + notionMigrationReportMakingsTable + `_page]] ON {{` + notionMigrationReportMakingsTable + `}} ([[page_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeNotionMigrationReportMakingsSchema(app)
}

func validateNativeNotionMigrationReportMakingsSchema(app core.App) error {
	var made int
	if err := app.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM pragma_table_info({:table}) WHERE [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] LIKE 'idx_' || {:table} || '%')`).
		Bind(dbx.Params{"table": notionMigrationReportMakingsTable}).Row(&made); err != nil {
		return err
	}
	if made != 7 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
