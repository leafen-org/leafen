package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether a person's search window searches every workspace they reach, or
// keeps to the one open, is the person's: their account keeps it beside its
// display preferences (account_display_preferences.go carries it as
// searchAllWorkspaces), so it holds on every device, whether or not the window
// keeps its filters from one search to the next. Every workspace unless they
// chose otherwise; the window's "this workspace" chip and the switch under
// Settings › Preferences › Search change the same value
// (workspace_search_everywhere.go searches them).

func ensureNativeAccountSearchWorkspacesSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_account_display_preferences}}
		ADD COLUMN [[search_all_workspaces]] INTEGER NOT NULL DEFAULT 1 CHECK ([[search_all_workspaces]] IN (0, 1))`).Execute(); err != nil {
		return err
	}
	return validateNativeAccountSearchWorkspacesSchema(app)
}

func validateNativeAccountSearchWorkspacesSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_account_display_preferences')
		WHERE [[name]] = 'search_all_workspaces' AND [[notnull]] = 1 AND [[dflt_value]] = '1'`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
