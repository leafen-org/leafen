package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A share of a database that lets someone read it or comment on it may let
// them make pages in it too (share_page_making.go): one of a full-page
// database's page, and one of a database's own. No share made before does.

func ensureNativeSharePageMakingSchema(app core.App) error {
	for _, table := range []string{"leafen_page_permissions", databaseSharesTable} {
		held, err := sharePageMakingColumns(app, table)
		if err != nil {
			return err
		}
		if held > 0 {
			continue
		}
		if _, err := app.DB().NewQuery("ALTER TABLE `" + table + "` ADD COLUMN `makes_pages` INTEGER NOT NULL DEFAULT 0 " +
			"CHECK (`makes_pages` IN (0,1))").Execute(); err != nil {
			return err
		}
	}
	return validateNativeSharePageMakingSchema(app)
}

func validateNativeSharePageMakingSchema(app core.App) error {
	for _, table := range []string{"leafen_page_permissions", databaseSharesTable} {
		if held, err := sharePageMakingColumns(app, table); err != nil {
			return err
		} else if held != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " keeps no page making")
		}
	}
	return nil
}

func sharePageMakingColumns(app core.App, table string) (int, error) {
	var count int
	err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info('" + table + "') WHERE [[name]] = 'makes_pages' AND [[notnull]] = 1").Row(&count)
	return count, err
}
