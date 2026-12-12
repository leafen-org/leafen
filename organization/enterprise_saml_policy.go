package organization

import (
	"database/sql"
	"errors"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Single sign-on an SSO connection requires: of the accounts on its
// verified domains, or of them and every person its directory sent. The
// server's administrators and the connection's administrators, who keep the
// sign-in settings, are left alone, so a broken identity provider never
// shuts out everyone who could fix it.

// samlHeldAccountsSQL selects the accounts a connection's enforcement holds
// to its single sign-on, the connection bound as {:connectionId}.
func samlHeldAccountsSQL(enforcement string) string {
	held := `SELECT [[user]].[[id]] FROM {{users}} [[user]] WHERE EXISTS (` +
		connectionManagedDomainSQL("{:connectionId}", "[[user]].[[id]]") + `)`
	if enforcement == leafen.SAMLEnforcementAllMembers {
		held += ` UNION SELECT [[person]].[[user_id]] FROM {{leafen_sso_people}} [[person]]
			WHERE [[person]].[[connection_id]] = {:connectionId}`
	}
	return `SELECT [[id]] FROM (` + held + `) WHERE [[id]] NOT IN (SELECT [[user_id]] FROM {{leafen_administrators}})
		AND [[id]] NOT IN (SELECT [[user_id]] FROM {{leafen_sso_connection_administrators}} WHERE [[connection_id]] = {:connectionId})`
}

// endAccessForSAMLEnforcement ends every way in of the accounts a
// connection's enforcement now holds to single sign-on: their logins on
// every browser and app, and what acts as them without one — their AI
// connections, personal access tokens and the connection and device codes
// not traded yet — as none of these went through the provider. Each signs
// in again through it and connects again from there (leafen.EndAccountsAccess,
// a statement of each kind for many).
func endAccessForSAMLEnforcement(app core.App, connectionID string, enforcement string) error {
	if enforcement == leafen.SAMLEnforcementOptional {
		return nil
	}
	held := []string{}
	if err := app.DB().NewQuery(samlHeldAccountsSQL(enforcement)).
		Bind(dbx.Params{"connectionId": connectionID}).Column(&held); err != nil {
		return err
	}
	_, err := leafen.EndAccountsAccess(app, held)
	return err
}

// authorizeSSOSignIn refuses a sign-in other than through the SAML provider
// of a connection that requires single sign-on of the person.
func authorizeSSOSignIn(
	app core.App,
	userID string,
	method string,
	providerID string,
) error {
	method = strings.TrimSpace(method)
	providerID = strings.TrimSpace(providerID)
	providers := []struct {
		ID           string `db:"id"`
		ConnectionID string `db:"connection_id"`
		Enforcement  string `db:"enforcement"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[connection_id]], [[enforcement]] FROM {{leafen_saml_providers}}
		WHERE [[enabled]] = 1 AND [[enforcement]] != 'optional' AND NOT ({:method} = 'saml' AND [[id]] = {:providerId})
		ORDER BY [[connection_id]]`).Bind(dbx.Params{"method": method, "providerId": providerID}).All(&providers); err != nil {
		return err
	}
	for _, provider := range providers {
		var held string
		err := app.DB().NewQuery(`SELECT [[id]] FROM (` + samlHeldAccountsSQL(provider.Enforcement) + `) WHERE [[id]] = {:userId}`).
			Bind(dbx.Params{"connectionId": provider.ConnectionID, "userId": userID}).Row(&held)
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
