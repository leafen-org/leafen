package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Which of the server's people an SSO connection reaches, in one place: the
// server's managed-users page (the organization module) changes, suspends,
// deletes and signs out those its connections reach, and a service ends a
// person's sessions for one of a connection's administrators by the same
// rule (service_sign_ins.go). A connection manages the accounts on its
// verified domains; its administrators act on any of them but themselves
// and those it keeps out of its reach (ssoProtectedAccountSQL).

var (
	// errSSOManagedPersonNotFound is a person no connection in reach
	// manages.
	errSSOManagedPersonNotFound = errors.New("LEAFEN_MANAGED_USER_NOT_FOUND")
	// errSSOManagedPersonProtected is the administrator acting themself, or
	// someone the connection keeps out of its reach.
	errSSOManagedPersonProtected = errors.New("LEAFEN_MANAGED_USER_PROTECTED")
)

// ssoManagedPersonSQL is true of an account ([[user]]) on a verified domain
// of a connection in scope ({:ssoScope}).
var ssoManagedPersonSQL = `EXISTS (SELECT 1 FROM {{leafen_server_domains}} [[domain]]
		WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[connection_id]] != ''
			AND ` + ssoScopeSQL("[[domain]].[[connection_id]]") + `
			AND [[domain]].[[domain]] IN (` + managedAccountDomainSQL("[[user]].[[id]]") + `))`

// ssoScopeOf is the scope of one connection, as ssoScopeSQL reads it.
func ssoScopeOf(connectionID string) string {
	encoded, _ := json.Marshal([]string{connectionID})
	return string(encoded)
}

// ssoManagedPersonConnection is the connection in scope that manages a
// person: the one of their domain, else the one that suspended them.
func ssoManagedPersonConnection(app core.App, scope, userID string) (string, error) {
	var connectionID string
	err := app.DB().NewQuery(`SELECT [[connection_id]] FROM (
			SELECT [[domain]].[[connection_id]] FROM {{leafen_server_domains}} [[domain]]
			WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[connection_id]] != ''
				AND ` + ssoScopeSQL("[[domain]].[[connection_id]]") + `
				AND [[domain]].[[domain]] IN (` + managedAccountDomainSQL("{:userId}") + `)
			UNION ALL
			SELECT [[suspension]].[[connection_id]] FROM {{leafen_managed_user_suspensions}} [[suspension]]
			WHERE [[suspension]].[[user_id]] = {:userId} AND ` + ssoScopeSQL("[[suspension]].[[connection_id]]") + `
		) ORDER BY [[connection_id]] LIMIT 1`).Bind(dbx.Params{"ssoScope": scope, "userId": userID}).Row(&connectionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errSSOManagedPersonNotFound
	}
	return connectionID, err
}

// ssoConnectionActsOn holds an action of actorID's through a connection to
// userID: someone on the connection's verified domains other than the
// administrator acting and those the connection keeps out of its reach.
func ssoConnectionActsOn(app core.App, connectionID, actorID, userID string) error {
	var managed int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{users}} [[user]] WHERE [[user]].[[id]] = {:userId} AND ` + ssoManagedPersonSQL).
		Bind(dbx.Params{"ssoScope": ssoScopeOf(connectionID), "userId": userID}).Row(&managed); err != nil {
		return err
	}
	if userID == "" || managed != 1 {
		return errSSOManagedPersonNotFound
	}
	if userID == actorID {
		return errSSOManagedPersonProtected
	}
	protected, err := ssoAccountProtected(app, connectionID, userID)
	if err != nil {
		return err
	}
	if protected {
		return errSSOManagedPersonProtected
	}
	return nil
}

// ssoConnectionReaching is the connection of those actorID administers
// through which they act on userID, or errSSOManagedPersonNotFound or
// errSSOManagedPersonProtected when none does: the managed-users page's
// rule for one person, for an administrator of connections who isn't the
// server's.
func ssoConnectionReaching(app core.App, actorID, userID string) (string, error) {
	held, err := ssoConnectionsAdministeredBy(app, actorID)
	if err != nil {
		return "", err
	}
	if len(held) == 0 {
		return "", errSSOManagedPersonNotFound
	}
	connectionID, err := ssoManagedPersonConnection(app, ssoAuthority{PrincipalID: actorID, Connections: held}.ScopeJSON(), userID)
	if err != nil {
		return "", err
	}
	return connectionID, ssoConnectionActsOn(app, connectionID, actorID, userID)
}
