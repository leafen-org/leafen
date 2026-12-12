package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 937 keeps where each person's memory is in a workspace, as
// Notion's MCP keeps it (mcp_memory_place.go): their About page
// (memory_page_id) and their Memories database (memory_database_id), on
// their profile in that workspace. Both are "" until their first memory is
// saved there.

func ensureNativePersonMemoryPlaceSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_workspace_person_profiles}} ADD COLUMN [[memory_page_id]] TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE {{leafen_workspace_person_profiles}} ADD COLUMN [[memory_database_id]] TEXT NOT NULL DEFAULT ''`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePersonMemoryPlaceSchema(app)
}

func validateNativePersonMemoryPlaceSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_workspace_person_profiles')
		WHERE [[name]] IN ('memory_page_id', 'memory_database_id') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
