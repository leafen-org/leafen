package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 921 marks, among the addresses accounts hold unproven, the one
// an account signed up with where the server asked no confirmation
// (signup = 1): its password reset link still goes there
// (passwordResetReaches), unlike one added later while no mail could confirm
// it or given by a copied invitation link. Kept addresses are marked by
// their account's password sign-up, which the sign-in records keep with the
// address it used; one a copied invitation link gave, which the invitation's
// workspace trusts, stays unmarked. One with no such record stays unmarked,
// as every unproven address was before.

func ensureNativeUnprovenSignupEmailsSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_unproven_account_emails}}
			ADD COLUMN [[signup]] INTEGER NOT NULL DEFAULT 0 CHECK ([[signup]] IN (0, 1))`,
		`UPDATE {{leafen_unproven_account_emails}} SET [[signup]] = 1
			WHERE EXISTS (SELECT 1 FROM {{leafen_auth_audit_events}} [[event]]
				WHERE [[event]].[[owner_id]] = {{leafen_unproven_account_emails}}.[[user_id]]
				AND lower(trim([[event]].[[target_email]])) = {{leafen_unproven_account_emails}}.[[email]]
				AND [[event]].[[method]] = 'password_signup' AND [[event]].[[outcome]] = 'success')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_trusted_account_emails}} [[trusted]]
				WHERE [[trusted]].[[user_id]] = {{leafen_unproven_account_emails}}.[[user_id]]
				AND [[trusted]].[[email]] = {{leafen_unproven_account_emails}}.[[email]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeUnprovenSignupEmailsSchema(app)
}

func validateNativeUnprovenSignupEmailsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_unproven_account_emails')
		WHERE [[name]] = 'signup' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
