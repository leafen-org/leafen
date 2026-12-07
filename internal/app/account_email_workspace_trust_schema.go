package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 918 keeps the addresses a workspace trusts that the server
// doesn't (account_email_workspace_trust.go): an email invitation's address
// its link, copied rather than mailed, gave an account, which counts as the
// account's inside the workspace the invitation was of. Accounts made before
// it keep their addresses as they were: nothing tells a mailed link from a
// copied one that was opened then.

const workspaceTrustedAccountEmailsTable = "leafen_workspace_trusted_account_emails"

func ensureNativeWorkspaceTrustedAccountEmailsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_workspace_trusted_account_emails}} (
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[email]] TEXT NOT NULL CHECK ([[email]] = lower(trim([[email]])) AND [[email]] <> ''),
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] > 0),
			PRIMARY KEY ([[workspace_id]], [[email]])
		)`,
		`CREATE INDEX [[idx_leafen_workspace_trusted_account_emails_user]]
			ON {{leafen_workspace_trusted_account_emails}} ([[user_id]], [[workspace_id]], [[email]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeWorkspaceTrustedAccountEmailsSchema(app)
}

func validateNativeWorkspaceTrustedAccountEmailsSchema(app core.App) error {
	var columns, indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_workspace_trusted_account_emails')
		WHERE [[notnull]] = 1 AND [[name]] IN ('workspace_id', 'email', 'user_id', 'created_at')`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index'
		AND [[name]] = 'idx_leafen_workspace_trusted_account_emails_user'`).Row(&indexes); err != nil {
		return err
	}
	if columns != 4 || indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
