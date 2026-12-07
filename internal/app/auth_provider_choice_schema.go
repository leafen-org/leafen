package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 920 keeps the choice a sign-in waits on when a sign-in provider
// or an organization's SSO proved an address an account holds unproven
// (auth_provider_choice.go): one row per sign-in, by the hash of the code its
// browser holds, until it is chosen or runs out.

const authProviderChoicesTable = "leafen_auth_provider_choices"

func ensureNativeAuthProviderChoicesSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_auth_provider_choices}} (
			[[code_hash]] TEXT PRIMARY KEY NOT NULL,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[email]] TEXT NOT NULL CHECK ([[email]] = lower(trim([[email]])) AND [[email]] <> ''),
			[[name]] TEXT NOT NULL DEFAULT '',
			[[provider]] TEXT NOT NULL CHECK ([[provider]] <> ''),
			[[issuer]] TEXT NOT NULL DEFAULT '',
			[[subject]] TEXT NOT NULL DEFAULT '',
			[[account]] INTEGER NOT NULL CHECK ([[account]] IN (0, 1)),
			[[new_account]] INTEGER NOT NULL CHECK ([[new_account]] IN (0, 1)),
			[[expires_at]] INTEGER NOT NULL,
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] > 0)
		)`,
		`CREATE INDEX [[idx_leafen_auth_provider_choices_account_cleanup]]
			ON {{leafen_auth_provider_choices}} ([[user_id]], [[code_hash]])`,
		`CREATE INDEX [[idx_leafen_auth_provider_choices_expiry]]
			ON {{leafen_auth_provider_choices}} ([[expires_at]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAuthProviderChoicesSchema(app)
}

func validateNativeAuthProviderChoicesSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_auth_provider_choices')
		WHERE [[notnull]] = 1 AND [[name]] IN ('code_hash', 'user_id', 'email', 'name', 'provider', 'issuer',
			'subject', 'account', 'new_account', 'expires_at', 'created_at')`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index'
		AND [[name]] IN ('idx_leafen_auth_provider_choices_account_cleanup', 'idx_leafen_auth_provider_choices_expiry')`).Row(&indexes); err != nil {
		return err
	}
	if columns != 11 || indexes != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
