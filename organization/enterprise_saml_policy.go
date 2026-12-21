package organization

import (
	"database/sql"
	"errors"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Single sign-on an SSO connection requires, through whichever login it has
// on, SAML or OIDC: of the accounts on its verified domains, or of them and
// every person of the connection — those its directory sent and those
// linked to its OIDC login. The server's administrators and the
// connection's administrators, who keep the sign-in settings, are left
// alone, so a broken identity provider never shuts out everyone who could
// fix it.

// connectionSSOEnforcement is what a connection requires: its login's rule,
// optional with none on.
func connectionSSOEnforcement(app core.App, connectionID string) (string, error) {
	enforcement := leafen.SAMLEnforcementOptional
	err := app.DB().NewQuery(`SELECT [[enforcement]] FROM (` + connectionLoginsSQL + `) WHERE [[connection_id]] = {:connectionId} LIMIT 1`).
		Bind(dbx.Params{"connectionId": connectionID}).Row(&enforcement)
	if errors.Is(err, sql.ErrNoRows) {
		return leafen.SAMLEnforcementOptional, nil
	}
	return enforcement, err
}

// turnOffConnectionLogin turns the connection's other login off, its
// settings kept, as one it has just been given takes its place.
func turnOffConnectionLogin(app core.App, access ssoConnectionAccess, table, action, target string) error {
	login := struct {
		ID     string `db:"id"`
		People string `db:"people"`
	}{}
	people := "''"
	if table == "leafen_oidc_providers" {
		people = "[[people]]"
	}
	err := app.DB().NewQuery(`SELECT [[id]], ` + people + ` AS [[people]] FROM {{` + table + `}}
		WHERE [[connection_id]] = {:connectionId} AND [[enabled]] = 1`).
		Bind(dbx.Params{"connectionId": access.ConnectionID}).One(&login)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if login.People == leafen.OIDCPeopleAnyone && !access.Administrator {
		return errOIDCAnyoneAdministratorsOnly
	}
	if _, err := app.DB().NewQuery(`UPDATE {{` + table + `}}
		SET [[enabled]] = 0, [[enforcement]] = 'optional', [[revision]] = [[revision]] + 1 WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": login.ID}).Execute(); err != nil {
		return err
	}
	return recordConnectionAudit(app, access.ConnectionID, access.PrincipalID, action, target, login.ID, nil)
}

// ssoHeldAccountsSQL selects the accounts a connection's enforcement holds
// to its single sign-on, the connection bound as {:connectionId}. A person
// its OIDC login linked is held by the connection of their own domain
// instead, where another has it.
func ssoHeldAccountsSQL(enforcement string) string {
	held := `SELECT [[user]].[[id]] FROM {{users}} [[user]] WHERE [[user]].[[id]] IN (` +
		connectionManagedAccountsSQL("{:connectionId}") + `)`
	if enforcement == leafen.SAMLEnforcementAllMembers {
		held += ` UNION SELECT [[person]].[[user_id]] FROM {{leafen_sso_people}} [[person]]
			WHERE [[person]].[[connection_id]] = {:connectionId}
			UNION SELECT [[link]].[[recordRef]] FROM {{_externalAuths}} [[link]]
			JOIN {{leafen_oidc_providers}} [[login]] ON [[login]].[[id]] = [[link]].[[provider]]
			WHERE [[login]].[[connection_id]] = {:connectionId} AND NOT EXISTS (
				SELECT 1 FROM {{leafen_server_domains}} [[other]]
				WHERE [[other]].[[status]] = 'verified' AND [[other]].[[connection_id]] NOT IN ('', {:connectionId})
					AND [[other]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL("[[link]].[[recordRef]]") + `))`
	}
	return `SELECT [[id]] FROM (` + held + `) WHERE [[id]] NOT IN (SELECT [[user_id]] FROM {{leafen_administrators}})
		AND [[id]] NOT IN (SELECT [[user_id]] FROM {{leafen_sso_connection_administrators}} WHERE [[connection_id]] = {:connectionId})`
}

// endAccessForNewEnforcement ends the ways in of those the connection now
// requires single sign-on of, when a change of its login made it require
// more than before.
func endAccessForNewEnforcement(app core.App, connectionID, before string) error {
	now, err := connectionSSOEnforcement(app, connectionID)
	if err != nil || now == before {
		return err
	}
	return endAccessForSSOEnforcement(app, connectionID, now)
}

// endAccessForSSOEnforcement ends every way in of the accounts a
// connection's enforcement now holds to single sign-on: their logins on
// every browser and app, and what acts as them without one — their AI
// connections, personal access tokens and the connection and device codes
// not traded yet — as none of these went through the provider. Each signs
// in again through it and connects again from there (leafen.EndAccountsAccess,
// a statement of each kind for many).
func endAccessForSSOEnforcement(app core.App, connectionID string, enforcement string) error {
	if enforcement == leafen.SAMLEnforcementOptional {
		return nil
	}
	held := []string{}
	if err := app.DB().NewQuery(ssoHeldAccountsSQL(enforcement)).
		Bind(dbx.Params{"connectionId": connectionID}).Column(&held); err != nil {
		return err
	}
	_, err := leafen.EndAccountsAccess(app, held)
	return err
}

// authorizeSSOSignIn refuses a sign-in other than through the login of a
// connection that requires single sign-on of the person.
func authorizeSSOSignIn(
	app core.App,
	userID string,
	method string,
	providerID string,
) error {
	// A session's method is the connection's: its OIDC login signs in as a
	// sign-in provider does.
	if method = strings.TrimSpace(method); method == leafen.SSOSignInMethodOIDC {
		method = leafen.SSOMethodOIDC
	}
	logins := []struct {
		ConnectionID string `db:"connection_id"`
		Enforcement  string `db:"enforcement"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[connection_id]], [[enforcement]] FROM (` + connectionLoginsSQL + `)
		WHERE [[enforcement]] != 'optional' AND NOT ([[method]] = {:method} AND [[id]] = {:providerId})
		ORDER BY [[connection_id]]`).Bind(dbx.Params{"method": method, "providerId": strings.TrimSpace(providerID)}).All(&logins); err != nil {
		return err
	}
	for _, login := range logins {
		var held string
		err := app.DB().NewQuery(`SELECT [[id]] FROM (` + ssoHeldAccountsSQL(login.Enforcement) + `) WHERE [[id]] = {:userId}`).
			Bind(dbx.Params{"connectionId": login.ConnectionID, "userId": userID}).Row(&held)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		return leafen.ErrSAMLRequired
	}
	return nil
}
