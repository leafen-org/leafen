package app

import (
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1032: the accounts a company's SAML login or directory made are told from
// the rest (company_made_accounts.go), those made before as well. Their
// password was kept as one their person knows, and asked for.
//
// An account is one of them only where what is kept shows both that a
// company made it and that no one was given its password since; any doubt
// leaves it as it is, its password one its person knows. Marked wrongly, an
// account whose person does know a password would be asked for its company's
// login in its place.

// companyMadeBefore picks the accounts a company made whose password no one
// was given since.
//
// Made by a company: its directory's person was made in the account's own
// transaction, before any login of it — the person's row now, or the
// membership their organization kept of them before connections had people
// of their own —, or the first login the log holds of it is a SAML one. The
// log keeps every login from the first, and each other way of making an
// account leaves one of its own there first (a sign-up, an invitation
// accepted, a provider's login), or a mark below.
//
// Its password given since: a sign-up or a login by a password; one an
// administrator, the command line or the account's managers left it to
// choose; a reset mailed to it, used or not, as one asked for later takes
// the place of the one used; or known already to be one no one knows, by a
// way that isn't its company's. The server's owner set the server up.
const companyMadeBefore = `
	SELECT [[user]].[[id]] FROM {{users}} [[user]]
	WHERE (EXISTS (SELECT 1 FROM {{leafen_sso_people}} [[person]] WHERE [[person]].[[user_id]] = [[user]].[[id]]
				AND abs([[person]].[[created_at]] - (julianday([[user]].[[created]]) - 2440587.5) * 86400000) < 5000
				AND NOT EXISTS (SELECT 1 FROM {{leafen_auth_audit_events}} [[before]] WHERE [[before]].[[owner_id]] = [[user]].[[id]]
					AND [[before]].[[outcome]] = 'success' AND [[before]].[[occurred_at]] < [[person]].[[created_at]] * 1000000))
			OR EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[member]] WHERE [[member]].[[user]] = [[user]].[[id]]
				AND [[member]].[[scim_managed]] = 1
				AND abs(julianday([[member]].[[created]]) - julianday([[user]].[[created]])) * 86400 < 5
				AND NOT EXISTS (SELECT 1 FROM {{leafen_auth_audit_events}} [[before]] WHERE [[before]].[[owner_id]] = [[user]].[[id]]
					AND [[before]].[[outcome]] = 'success'
					AND [[before]].[[occurred_at]] < (julianday([[member]].[[created]]) - 2440587.5) * 86400000000000))
			OR (SELECT [[first]].[[method]] FROM {{leafen_auth_audit_events}} [[first]] WHERE [[first]].[[owner_id]] = [[user]].[[id]]
				AND [[first]].[[outcome]] = 'success' ORDER BY [[first]].[[occurred_at]], [[first]].[[id]] LIMIT 1) = 'saml_signin')
		AND [[user]].[[id]] NOT IN (SELECT [[owner_id]] FROM {{leafen_account_unknown_passwords}})
		AND [[user]].[[id]] NOT IN (SELECT [[owner_id]] FROM {{leafen_account_password_state}})
		AND [[user]].[[id]] NOT IN (SELECT [[target_user_id]] FROM {{leafen_administrator_account_audit_events}}
			WHERE [[action]] = 'create' OR [[action]] LIKE '%password%')
		AND [[user]].[[id]] NOT IN (SELECT [[user_id]] FROM {{leafen_auth_messages}} WHERE [[kind]] = 'password_reset')
		AND [[user]].[[id]] NOT IN (SELECT [[user_id]] FROM {{leafen_administrators}} WHERE [[server_owner]] = 1)
		AND NOT EXISTS (SELECT 1 FROM {{leafen_auth_audit_events}} [[typed]] WHERE [[typed]].[[owner_id]] = [[user]].[[id]]
			AND [[typed]].[[outcome]] = 'success' AND [[typed]].[[method]] IN ('password_signup', 'password_signin', 'setup'))`

func ensureNativeCompanyMadeAccountsSchema(app core.App) error {
	if _, err := app.DB().NewQuery("CREATE TABLE `leafen_company_made_accounts` (" +
		"`owner_id` TEXT PRIMARY KEY NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
		"`made_at` INTEGER NOT NULL CHECK (`made_at` > 0), " +
		"`password_unknown` INTEGER NOT NULL CHECK (`password_unknown` IN (0, 1)))").Execute(); err != nil {
		return err
	}
	marked, err := app.DB().NewQuery(`INSERT INTO {{leafen_company_made_accounts}} ([[owner_id]], [[made_at]], [[password_unknown]])
		SELECT [[id]], {:now}, 1 FROM (` + companyMadeBefore + `)`).
		Bind(dbx.Params{"now": time.Now().UTC().UnixMilli()}).Execute()
	if err != nil {
		return err
	}
	if count, err := marked.RowsAffected(); err == nil && count > 0 {
		app.Logger().Info("leafen: accounts a company's login or directory made are asked for it, not for a password no one knows", "accounts", count)
	}
	return validateNativeCompanyMadeAccountsSchema(app)
}

func validateNativeCompanyMadeAccountsSchema(app core.App) error {
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[name]] FROM pragma_table_info({:table})`).
		Bind(dbx.Params{"table": companyMadeAccountsTable}).Column(&held); err != nil {
		return err
	}
	// 1041 adds one more (company_made_oidc_schema.go).
	if !strings.HasPrefix(strings.Join(held, ","), "owner_id,made_at,password_unknown") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + companyMadeAccountsTable + " doesn't have the columns of the accounts a company made")
	}
	return nil
}
