package organization

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Managed people are the server's: the accounts on the verified domains of
// an SSO connection, which that connection manages. The server's
// administrators act on every connection's people, a connection's
// administrators on theirs (internal/app/sso_connections.go); a call may
// narrow the people to one connection (?connection=). The server's audit log
// keeps what is done to them; which workspaces are external to them the
// documents' own rules say (leafen.SSOExternalWorkspaceSQL).

// managedAuthorization is who acts on managed people and over which.
type managedAuthorization struct {
	PrincipalID string
	// The connections the call reaches, as SSOScopeSQL reads them; "" for
	// every one.
	Scope string
	// For one person's action: their connection.
	ConnectionID string
	// The server's administrator, who holds every connection — those taken
	// away too, whose suspensions stay.
	Administrator bool
}

// managedPersonSQL is true of an account on a verified domain of a
// connection in scope ({:ssoScope}).
var managedPersonSQL = `EXISTS (SELECT 1 FROM {{leafen_server_domains}} [[domain]]
		WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[connection_id]] != ''
			AND ` + leafen.SSOScopeSQL("[[domain]].[[connection_id]]") + `
			AND [[domain]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL("[[user]].[[id]]") + `))`

// suspendedPersonSQL is true of an account a connection in scope suspended,
// whom it may still see and unsuspend after their email leaves its domains.
// What a person is said to be (suspended, to be deleted) is the server's
// (suspendedAnywhereSQL), whoever's connection did it.
var suspendedPersonSQL = `EXISTS (SELECT 1 FROM {{leafen_managed_user_suspensions}} [[suspension]]
		WHERE ` + leafen.SSOScopeSQL("[[suspension]].[[connection_id]]") + ` AND [[suspension]].[[user_id]] = [[user]].[[id]])`

// suspendedAnywhereSQL is true of an account any SSO connection suspended —
// one in scope, another, or one taken away whose suspensions stay — as the
// server holds it suspended: Managed accounts says it for whoever reads it.
// Only the connection that suspended someone, and the server's
// administrators, lift it (heldElsewhereSQL).
var suspendedAnywhereSQL = `EXISTS (SELECT 1 FROM {{leafen_managed_user_suspensions}} [[held]]
		WHERE [[held]].[[user_id]] = [[user]].[[id]])`

// heldElsewhereSQL is true of an account suspended, or to be deleted, by no
// connection in scope but another or one taken away: a connection's
// administrator sees it and the server's administrators lift it.
var heldElsewhereSQL = `(` + suspendedAnywhereSQL + ` AND NOT ` + suspendedPersonSQL + `)`

// scopeOf is the scope of one connection.
func scopeOf(connectionID string) string {
	encoded, _ := json.Marshal([]string{connectionID})
	return string(encoded)
}

// authorizeManagedUsers holds the managed people to the server's
// administrators and their connections' administrators; a call naming a
// person ({userId}) is about that person's connection.
func authorizeManagedUsers(event *core.RequestEvent) (managedAuthorization, bool) {
	authority, ok := leafen.SSOAuthorityOfRequest(event)
	if !ok {
		return managedAuthorization{}, false
	}
	authorization := managedAuthorization{PrincipalID: authority.PrincipalID, Scope: authority.ScopeJSON(), Administrator: authority.Administrator}
	if connectionID := strings.TrimSpace(event.Request.URL.Query().Get("connection")); connectionID != "" {
		if !authority.Holds(connectionID) {
			_ = ssoAPIError(event, leafen.ErrSSOConnectionNotHeld, "managed-connection")
			return managedAuthorization{}, false
		}
		authorization.Scope = scopeOf(connectionID)
		authorization.ConnectionID = connectionID
	}
	if userID := strings.TrimSpace(event.Request.PathValue("userId")); userID != "" {
		connectionID, err := managedPersonConnection(event.App, authorization.Scope, userID)
		if err != nil {
			_ = managedUsersError(event, err, "authorize")
			return managedAuthorization{}, false
		}
		authorization.Scope, authorization.ConnectionID = scopeOf(connectionID), connectionID
	}
	return authorization, true
}

// managedPersonConnection is the connection in scope that manages a person:
// the one of their domain, else the one that suspended them.
func managedPersonConnection(app core.App, scope, userID string) (string, error) {
	var connectionID string
	err := app.DB().NewQuery(`SELECT [[connection_id]] FROM (
			SELECT [[domain]].[[connection_id]] FROM {{leafen_server_domains}} [[domain]]
			WHERE [[domain]].[[status]] = 'verified' AND [[domain]].[[connection_id]] != ''
				AND ` + leafen.SSOScopeSQL("[[domain]].[[connection_id]]") + `
				AND [[domain]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL("{:userId}") + `)
			UNION ALL
			SELECT [[suspension]].[[connection_id]] FROM {{leafen_managed_user_suspensions}} [[suspension]]
			WHERE [[suspension]].[[user_id]] = {:userId} AND ` + leafen.SSOScopeSQL("[[suspension]].[[connection_id]]") + `
		) ORDER BY [[connection_id]] LIMIT 1`).Bind(dbx.Params{"ssoScope": scope, "userId": userID}).Row(&connectionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errManagedUserNotFound
	}
	return connectionID, err
}

// recordManagedAudit keeps a line of an action on a managed person in the
// server's audit log, under their connection.
func recordManagedAudit(app core.App, authorization managedAuthorization, event leafen.OrganizationAuditEvent) error {
	return recordConnectionAudit(app, authorization.ConnectionID, authorization.PrincipalID, event.Action,
		event.TargetType, event.TargetID, event.Metadata)
}

// managedUsersPath is where the managed people are listed, for refusals.
const managedUsersPath = "GET /admin/sso/managed-users"
