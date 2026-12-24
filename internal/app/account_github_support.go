package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// That an administrator pressed what asked for a star on GitHub before the
// start screen had its praise card, which keeps its own (account_praise_card.go).
// Nothing in this release's screens reads it; an app of an earlier one, or the
// server put back to one, still reads and keeps it, so the account does
// (account_display_preferences.go carries it as githubSupportOpened).

func ensureNativeAccountGitHubSupportSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_account_display_preferences}}
		ADD COLUMN [[github_support_opened]] INTEGER NOT NULL DEFAULT 0 CHECK ([[github_support_opened]] IN (0, 1))`).Execute(); err != nil {
		return err
	}
	return validateNativeAccountGitHubSupportSchema(app)
}

func validateNativeAccountGitHubSupportSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_account_display_preferences')
		WHERE [[name]] = 'github_support_opened' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
