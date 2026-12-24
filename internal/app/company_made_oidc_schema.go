package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1041: the accounts an SSO connection's OIDC login made, or took from a
// sign-up that never confirmed its address, are kept as a company's own
// (company_made_accounts.go), as its SAML login's and its directory's have
// been since 1032. They were kept with the accounts whose password no one
// knows, which are asked nothing before a first password or a first passkey.
//
// An account is one of them only where what is kept shows that it was made,
// or taken, in one transaction with its link to a connection's login; any
// doubt leaves it as it is. One whose person signed up first and linked the
// login later has a password of theirs, or had one: asked for the company's
// login in its place, it could be left with nothing to answer by.
//
// Whether its password is known now goes on as it is: an account whose
// person has chosen one since is asked for that, and for the company's login
// only once they remove it, as one made after this is.
//
// One whose own login isn't on here as this runs is kept, but not asked for
// it yet (let_go_at): it was asked nothing, and would be left with nothing to
// answer by. The company's login is asked for once it signs its person in
// again (companyLoggedIn).

// madeInOneStep is how far apart, in milliseconds, what one transaction
// writes may be told to be.
const madeInOneStep = "5000"

// recordMillis is a record's time as milliseconds.
func recordMillis(column string) string {
	return `CAST(round((julianday(` + column + `) - 2440587.5) * 86400000) AS INTEGER)`
}

// oidcMadeBefore picks the accounts a connection's OIDC login made: linked to
// it as they were made, and never made by an administrator nor come in first
// in another way — the log keeps every login from the first, a sign-up and an
// invitation taken among them, and an account whose first login was never
// finished has none.
var oidcMadeBefore = `
	SELECT [[user]].[[id]] FROM {{users}} [[user]]
	JOIN {{_externalAuths}} [[link]] ON [[link]].[[collectionRef]] = (SELECT [[id]] FROM {{_collections}} WHERE [[name]] = 'users') AND [[link]].[[recordRef]] = [[user]].[[id]]
	JOIN {{leafen_oidc_providers}} [[login]] ON [[login]].[[id]] = [[link]].[[provider]]
	WHERE ` + recordMillis("[[link]].[[created]]") + ` - ` + recordMillis("[[user]].[[created]]") + ` BETWEEN 0 AND ` + madeInOneStep + `
		AND COALESCE((SELECT [[first]].[[method]] FROM {{leafen_auth_audit_events}} [[first]] WHERE [[first]].[[owner_id]] = [[user]].[[id]]
			AND [[first]].[[outcome]] = 'success' ORDER BY [[first]].[[occurred_at]], [[first]].[[id]] LIMIT 1), 'oauth_signin') = 'oauth_signin'
		AND [[user]].[[id]] NOT IN (SELECT [[target_user_id]] FROM {{leafen_administrator_account_audit_events}} WHERE [[action]] = 'create')`

// companyTookBefore picks the sign-ups a connection's login or directory
// took: their password was replaced by one no one knows, and the link to the
// login, or the directory's person, made right after it in the same
// transaction. A person who removed their password while linked did so after
// the link was made.
var companyTookBefore = `
	SELECT [[unknown]].[[owner_id]] AS [[id]] FROM {{leafen_account_unknown_passwords}} [[unknown]]
	WHERE EXISTS (SELECT 1 FROM {{_externalAuths}} [[link]] JOIN {{leafen_oidc_providers}} [[login]] ON [[login]].[[id]] = [[link]].[[provider]]
			WHERE [[link]].[[collectionRef]] = (SELECT [[id]] FROM {{_collections}} WHERE [[name]] = 'users') AND [[link]].[[recordRef]] = [[unknown]].[[owner_id]]
				AND ` + recordMillis("[[link]].[[created]]") + ` - [[unknown]].[[since]] BETWEEN 0 AND ` + madeInOneStep + `
			UNION ALL SELECT 1 FROM {{leafen_sso_people}} [[person]] WHERE [[person]].[[user_id]] = [[unknown]].[[owner_id]]
				AND [[person]].[[created_at]] - [[unknown]].[[since]] BETWEEN 0 AND ` + madeInOneStep + `)
		AND (SELECT [[first]].[[method]] FROM {{leafen_auth_audit_events}} [[first]] WHERE [[first]].[[owner_id]] = [[unknown]].[[owner_id]]
			AND [[first]].[[outcome]] = 'success' ORDER BY [[first]].[[occurred_at]], [[first]].[[id]] LIMIT 1) = 'password_signup'
		AND NOT EXISTS (SELECT 1 FROM {{leafen_auth_audit_events}} [[typed]] WHERE [[typed]].[[owner_id]] = [[unknown]].[[owner_id]]
			AND [[typed]].[[outcome]] = 'success' AND [[typed]].[[method]] <> 'password_signup'
			AND [[typed]].[[occurred_at]] < [[unknown]].[[since]] * 1000000)`

// ownLoginOnBefore is true of an account ([[picked]]) that the very login it
// is linked to takes still, being on, or that of the connection whose
// directory sent it. Another connection that only holds its address's domain
// has never let it in, and doesn't count.
const ownLoginOnBefore = `EXISTS (SELECT 1 FROM (
		SELECT [[login]].[[connection_id]], [[login]].[[people]] = 'anyone' AS [[anyone]]
			FROM {{_externalAuths}} [[link]] JOIN {{leafen_oidc_providers}} [[login]] ON [[login]].[[id]] = [[link]].[[provider]]
			WHERE [[link]].[[collectionRef]] = (SELECT [[id]] FROM {{_collections}} WHERE [[name]] = 'users') AND [[link]].[[recordRef]] = [[picked]].[[id]] AND [[login]].[[enabled]] = 1
				AND [[login]].[[client_id]] <> '' AND [[login]].[[secret_cipher]] <> ''
		UNION SELECT [[sent]].[[connection_id]], 0 FROM {{leafen_sso_people}} [[sent]]
			WHERE [[sent]].[[user_id]] = [[picked]].[[id]]
				AND (EXISTS (SELECT 1 FROM {{leafen_saml_providers}} WHERE [[connection_id]] = [[sent]].[[connection_id]] AND [[enabled]] = 1)
					OR EXISTS (SELECT 1 FROM {{leafen_oidc_providers}} WHERE [[connection_id]] = [[sent]].[[connection_id]] AND [[enabled]] = 1
						AND [[client_id]] <> '' AND [[secret_cipher]] <> ''))) [[own]]
	WHERE ([[own]].[[anyone]] = 1 OR EXISTS (SELECT 1 FROM {{leafen_server_domains}} [[domain]]
			WHERE [[domain]].[[connection_id]] = [[own]].[[connection_id]] AND [[domain]].[[status]] = 'verified' AND [[domain]].[[domain]] IN (
				SELECT lower(substr([[email]], instr([[email]], '@') + 1)) FROM {{leafen_account_emails}} WHERE [[user_id]] = [[picked]].[[id]])))
		AND NOT EXISTS (SELECT 1 FROM {{leafen_sso_people}} [[person]] WHERE [[person]].[[user_id]] = [[picked]].[[id]]
			AND [[person]].[[connection_id]] = [[own]].[[connection_id]] AND [[person]].[[active]] = 0))`

func ensureNativeCompanyMadeOIDCAccountsSchema(app core.App) error {
	if _, err := app.DB().NewQuery("ALTER TABLE `" + companyMadeAccountsTable +
		"` ADD COLUMN `let_go_at` INTEGER NOT NULL DEFAULT 0 CHECK (`let_go_at` >= 0)").Execute(); err != nil {
		return err
	}
	params := dbx.Params{"now": time.Now().UTC().UnixMilli()}
	marked, err := app.DB().NewQuery(`INSERT INTO {{leafen_company_made_accounts}} ([[owner_id]], [[made_at]], [[password_unknown]], [[let_go_at]])
		SELECT [[picked]].[[id]], {:now}, EXISTS (SELECT 1 FROM {{leafen_account_unknown_passwords}} WHERE [[owner_id]] = [[picked]].[[id]]),
			CASE WHEN ` + ownLoginOnBefore + ` THEN 0 ELSE {:now} END
		FROM (` + oidcMadeBefore + ` UNION ` + companyTookBefore + `) [[picked]] WHERE true
		ON CONFLICT ([[owner_id]]) DO NOTHING`).Bind(params).Execute()
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_account_unknown_passwords}} WHERE [[owner_id]] IN (
		SELECT [[owner_id]] FROM {{leafen_company_made_accounts}} WHERE [[made_at]] = {:now} AND [[password_unknown]] = 1)`).
		Bind(params).Execute(); err != nil {
		return err
	}
	if count, err := marked.RowsAffected(); err == nil && count > 0 {
		app.Logger().Info("leafen: accounts a company's OIDC login made are asked for it before a first password or passkey", "accounts", count)
	}
	return validateNativeCompanyMadeOIDCAccountsSchema(app)
}

func validateNativeCompanyMadeOIDCAccountsSchema(app core.App) error {
	columns := 0
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info({:table}) WHERE `name` = 'let_go_at' AND `notnull` = 1").
		Bind(dbx.Params{"table": companyMadeAccountsTable}).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + companyMadeAccountsTable + " doesn't keep when a company's accounts were let go")
	}
	return nil
}
