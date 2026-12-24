package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account its company made — its SAML or OIDC login as its person first
// came in by it (auth_provider_identity.go), or its directory as it sent
// them (organization/enterprise_scim_resources.go) — is made with a password
// no one knows; so is a sign-up waiting to confirm its address, once one of
// them proves the address (account_email_signup_claim.go).
// leafen_company_made_accounts keeps that for each of them, whether its
// password is still that one, whether its company is gone from here
// (let_go_at, 0 while it isn't), and the connection its address's domain left
// (domain_gone_from). The server's Google login is no company's: its
// accounts are kept as those whose password no one knows.
//
// They are kept apart from the accounts whose password no one knows
// (account_password_known.go) for what they are asked. An account of those
// with nothing else to prove itself with is asked nothing, or the server's
// name; a company's always has a way, its company's login (person_check_sso.go),
// and is asked for it wherever one with a password is asked for that. So the
// row stays once its person has chosen a password: removed again, the
// account isn't left with nothing to be asked for. And a Leafen that doesn't
// know the table takes the password for one its person knows, which asks for
// it, rather than asking nothing.

const companyMadeAccountsTable = "leafen_company_made_accounts"

// MarkAccountCompanyMade records that a company's login or directory made
// the account just now, or took it as its own, its password one no one knows.
func MarkAccountCompanyMade(app core.App, ownerID string) error {
	_, err := app.DB().NewQuery(`INSERT INTO {{leafen_company_made_accounts}} ([[owner_id]], [[made_at]], [[password_unknown]])
		VALUES ({:owner}, {:now}, 1) ON CONFLICT ([[owner_id]]) DO NOTHING`).
		Bind(dbx.Params{"owner": ownerID, "now": time.Now().UTC().UnixMilli()}).Execute()
	if err != nil {
		return err
	}
	return endPasswordResetLinks(app, ownerID)
}

// claimAddressForCompany is claimUnprovenAddress for an address a company's
// login or directory proved.
func claimAddressForCompany(app core.App, user *core.Record, email, name string) error {
	return claimUnprovenAddress(app, user, email, name, true)
}

// accountCompanyMadeSQL is an SQL expression, true of an account, named by
// the expression given, that its company made and that is asked for its login:
// not one let go since (letGoOfConnectionAccounts).
func accountCompanyMadeSQL(ownerExpression string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_company_made_accounts}} [[company_kept]]
		WHERE [[company_kept]].[[owner_id]] = ` + ownerExpression + ` AND [[company_kept]].[[let_go_at]] = 0)`
}

// accountCompanyMade says whether a company's login or directory made the
// account, and is what it is asked for.
func accountCompanyMade(app core.App, ownerID string) (bool, error) {
	made := false
	err := app.DB().NewQuery(`SELECT ` + accountCompanyMadeSQL("{:owner}")).Bind(dbx.Params{"owner": ownerID}).Row(&made)
	return made, err
}

// letGoOfCompanyMade makes an account its company made one like any other
// whose password no one knows, where that company goes from the server and
// the account stays (server_reset_start.go): asked for a login that is here
// no more, its person could never give themselves another way in. A company's
// login that signs them in again takes it back (companyLoggedIn).
func letGoOfCompanyMade(app core.App, ownerID string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_company_made_accounts}} SET [[let_go_at]] = {:now}
		WHERE [[owner_id]] = {:owner} AND [[let_go_at]] = 0`).
		Bind(dbx.Params{"owner": ownerID, "now": time.Now().UTC().UnixMilli()}).Execute()
	return err
}

// companyLoggedIn notes that a connection's login just signed the account's
// person in: one its company made that was let go, or that no login of its
// company let in as this server began to keep them (company_made_oidc_schema.go),
// is asked for that login from now on, which works.
func companyLoggedIn(app core.App, ownerID string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_company_made_accounts}} SET [[let_go_at]] = 0
		WHERE [[owner_id]] = {:owner} AND [[let_go_at]] > 0`).Bind(dbx.Params{"owner": ownerID}).Execute()
	return err
}

// connectionAloneSQL is an SQL expression, true of a company-made account
// ([[made]]) that comes in by the connection {:connection} and by no other
// here: another that holds a verified domain of its addresses, whose OIDC
// login it is linked to, or whose directory sent it, and that has a login,
// on or off, is its company still. The connection held a domain of its
// addresses, too, where the domain was taken off it first
// (noteCompanyDomainGone).
func connectionAloneSQL() string {
	ties := func(connection, domains string) string {
		return `(EXISTS (SELECT 1 FROM {{leafen_server_domains}} [[domain]] WHERE [[domain]].[[connection_id]] ` + connection + domains + `
				AND [[domain]].[[domain]] IN (` + managedAccountDomainSQL("[[made]].[[owner_id]]") + `))
			OR EXISTS (SELECT 1 FROM {{_externalAuths}} [[link]] JOIN {{leafen_oidc_providers}} [[login]] ON [[login]].[[id]] = [[link]].[[provider]]
				WHERE [[link]].[[collectionRef]] = (SELECT [[id]] FROM {{_collections}} WHERE [[name]] = 'users') AND [[link]].[[recordRef]] = [[made]].[[owner_id]]
					AND [[login]].[[connection_id]] ` + connection + `)
			OR EXISTS (SELECT 1 FROM {{leafen_sso_people}} [[person]]
				WHERE [[person]].[[user_id]] = [[made]].[[owner_id]] AND [[person]].[[connection_id]] ` + connection + `))`
	}
	return `[[made]].[[let_go_at]] = 0 AND (` + ties(`= {:connection}`, "") + ` OR [[made]].[[domain_gone_from]] = {:connection}) AND NOT ` + ties(`IN (
		SELECT [[connection_id]] FROM {{leafen_saml_providers}} WHERE [[connection_id]] <> {:connection}
		UNION SELECT [[connection_id]] FROM {{leafen_oidc_providers}} WHERE [[connection_id]] <> {:connection})`, ` AND [[domain]].[[status]] = 'verified'`)
}

// noteCompanyDomainGone keeps, on the accounts a company made with an address
// on a domain, the connection the domain is about to leave: a SAML login
// knows its people by their domain alone, so once that is gone nothing else
// says which connection's they were. It lets go of no one by itself: the
// domain may come back, and until the connection is deleted its login is what
// they are asked for.
func noteCompanyDomainGone(app core.App, domain, connectionID string) error {
	if connectionID == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_company_made_accounts}} SET [[domain_gone_from]] = {:connection}
		WHERE [[let_go_at]] = 0 AND {:domain} IN (` + managedAccountDomainSQL("{{leafen_company_made_accounts}}.[[owner_id]]") + `)`).
		Bind(dbx.Params{"connection": connectionID, "domain": domain}).Execute()
	return err
}

// letGoOfConnectionAccounts lets go of the accounts a connection about to be
// deleted leaves with no company here (letGoOfCompanyMade), in the deletion's
// own transaction. One only turned off lets go of none: it may come back on,
// and its administrators say which.
func letGoOfConnectionAccounts(app core.App, connectionID string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_company_made_accounts}} SET [[let_go_at]] = {:now} WHERE [[owner_id]] IN (
		SELECT [[made]].[[owner_id]] FROM {{leafen_company_made_accounts}} [[made]] WHERE ` + connectionAloneSQL() + `)`).
		Bind(dbx.Params{"connection": connectionID, "now": time.Now().UTC().UnixMilli()}).Execute()
	return err
}

// accountsByConnectionAlone counts the accounts whose only way in is a
// connection's login: of those deleting it lets go of, the ones with neither
// a password nor a passkey.
func accountsByConnectionAlone(app core.App, connectionID string) (int, error) {
	count := 0
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_company_made_accounts}} [[made]] WHERE ` + connectionAloneSQL() + `
		AND ` + accountPasswordUnknownSQL("[[made]].[[owner_id]]") + `
		AND NOT EXISTS (SELECT 1 FROM {{leafen_passkeys}} [[passkey]] WHERE [[passkey]].[[user_id]] = [[made]].[[owner_id]])`).
		Bind(dbx.Params{"connection": connectionID}).Row(&count)
	return count, err
}

// companyLogin is the login of an SSO connection a person comes in by: its
// SAML or OIDC login, by its id, and the connection.
type companyLogin struct {
	Method       string `db:"method"`
	Provider     string `db:"provider"`
	ConnectionID string `db:"connection_id"`
	// Linked says it is one the account is linked to, not only one whose
	// connection holds the domain of an address of its.
	Linked bool `db:"linked"`
}

// companyLoginOf is the login the account's company has on now: the OIDC
// login the account is linked to, which has let it in, whatever its address;
// else, as the sign-in screen finds one, the login of the connection that
// holds the domain of the account's address, its own before others it added.
// It is one that takes its person still: not where the connection's directory
// turned them off, nor one another connection's required single sign-on
// refuses. false where none is on.
func companyLoginOf(app core.App, user *core.Record) (companyLogin, bool, error) {
	return connectionLoginOf(app, user, func(companyLogin) bool { return true })
}

// connectionLoginOf is companyLoginOf among the logins that count as the
// account's.
func connectionLoginOf(app core.App, user *core.Record, counts func(companyLogin) bool) (companyLogin, bool, error) {
	saml := `SELECT [[id]], [[connection_id]], '` + ssoMethodSAML + `' AS [[method]] FROM {{leafen_saml_providers}} WHERE [[enabled]] = 1
		UNION ALL `
	if organizationPolicy.SAMLLoginAgain == nil {
		saml = ""
	}
	const oidc = `SELECT [[id]], [[connection_id]], '` + ssoMethodOIDC + `' AS [[method]] FROM {{leafen_oidc_providers}}
		WHERE [[enabled]] = 1 AND [[client_id]] <> '' AND [[secret_cipher]] <> ''`
	logins := []companyLogin{}
	err := app.DB().NewQuery(`SELECT [[login]].[[method]], [[login]].[[id]] AS [[provider]], [[login]].[[connection_id]], [[login]].[[place]] = 0 AS [[linked]] FROM (
			SELECT [[linked]].*, 0 AS [[place]], [[link]].[[created]] AS [[at]] FROM (` + oidc + `) [[linked]]
				JOIN {{_externalAuths}} [[link]] ON [[link]].[[provider]] = [[linked]].[[id]]
					AND [[link]].[[collectionRef]] = {:users} AND [[link]].[[recordRef]] = {:user}
				JOIN {{leafen_oidc_providers}} [[takes]] ON [[takes]].[[id]] = [[linked]].[[id]]
				WHERE [[takes]].[[people]] = '` + oidcPeopleAnyone + `' OR EXISTS (` + ssoConnectionDomainsSQL("[[linked]].[[connection_id]]") + `
					AND [[sso_domain]].[[domain]] IN (` + managedAccountDomainSQL("{:user}") + `))
			UNION ALL SELECT [[on]].*, CASE WHEN [[domain]].[[domain]] = {:own} THEN 1 ELSE 2 END, [[domain]].[[domain]] FROM (` + saml + oidc + `) [[on]]
				JOIN {{leafen_server_domains}} [[domain]] ON [[domain]].[[connection_id]] = [[on]].[[connection_id]]
				WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[domain]] IN (` + managedAccountDomainSQL("{:user}") + `)) [[login]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_sso_people}} [[person]] WHERE [[person]].[[user_id]] = {:user}
			AND [[person]].[[connection_id]] = [[login]].[[connection_id]] AND [[person]].[[active]] = 0)
		ORDER BY [[login]].[[place]], [[login]].[[at]]`).
		Bind(dbx.Params{"user": user.Id, "users": user.Collection().Id, "own": emailDomain(user.Email())}).All(&logins)
	for _, login := range logins {
		if !counts(login) {
			continue
		}
		method := samlAuthenticationMethodSAML
		if login.Method == ssoMethodOIDC {
			method = samlAuthenticationMethodOAuth
		}
		err := authorizeEnterpriseSSOSignIn(app, user.Id, method, login.Provider)
		if err == nil || !errors.Is(err, errSAMLRequired) {
			return login, err == nil, err
		}
	}
	return companyLogin{}, false, err
}
