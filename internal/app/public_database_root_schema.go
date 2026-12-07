package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database in a page is published to the web on its own, as Notion's
// database opened alone is from its own share window (public_database_root.go):
// its site and the link that serves it keep the page holding it as their
// root, which they are deleted, moved and counted with, and name the
// database in it (root_container_id); a page's own site and link name none.

func ensureNativePublicDatabaseRootSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_public_share_links}} ADD COLUMN [[root_container_id]] TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE {{leafen_public_sites}} ADD COLUMN [[root_container_id]] TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX [[idx_leafen_public_sites_root_container]] ON {{leafen_public_sites}} ([[root_page_id]], [[root_container_id]])
			WHERE [[root_container_id]] <> ''`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePublicDatabaseRootSchema(app)
}

func validateNativePublicDatabaseRootSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM pragma_table_info('leafen_public_share_links') WHERE [[name]] = 'root_container_id' AND [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM pragma_table_info('leafen_public_sites') WHERE [[name]] = 'root_container_id' AND [[notnull]] = 1)`).
		Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index'
		AND [[name]] = 'idx_leafen_public_sites_root_container'`).Row(&indexes); err != nil {
		return err
	}
	if columns != 2 || indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
