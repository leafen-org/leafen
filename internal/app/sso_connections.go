package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who administers the server's sign-in (sso_connections_schema.go): its
// administrators every SSO connection, and the people an administrator made
// a connection's administrators that connection alone — its SAML and SCIM
// settings, its domains' people and its company groups. The routes for
// them are of class routeSSOConnection: the boundary admits a signed-in
// person, and the handler asks this file which connections they hold.

// ssoAuthority is who acts on the server's sign-in and over what.
type ssoAuthority struct {
	PrincipalID string
	// The server's administrator, who holds every connection.
	Administrator bool
	// The connections a connection administrator holds; nil for the
	// server's administrator.
	Connections []string
}

var errSSOConnectionNotHeld = errors.New(errorCodeSSOConnectionNotFound)

// Holds says whether the authority covers the connection.
func (authority ssoAuthority) Holds(connectionID string) bool {
	if authority.Administrator {
		return true
	}
	for _, held := range authority.Connections {
		if held == connectionID {
			return true
		}
	}
	return false
}

// ScopeJSON is the connections a query may reach, as a JSON list SQLite reads
// with json_each, or "" for every one.
func (authority ssoAuthority) ScopeJSON() string {
	if authority.Administrator {
		return ""
	}
	encoded, _ := json.Marshal(authority.Connections)
	return string(encoded)
}

// ssoScopeSQL is true of a connection the expression names that a scope
// (ScopeJSON, bound as {:ssoScope}) reaches.
func ssoScopeSQL(connection string) string {
	return `({:ssoScope} = '' OR ` + connection + ` IN (SELECT [[value]] FROM json_each({:ssoScope})))`
}

// ssoConnectionsAdministeredBy lists the connections a person administers.
func ssoConnectionsAdministeredBy(app core.App, userID string) ([]string, error) {
	held := []string{}
	err := app.DB().NewQuery(`SELECT [[connection_id]] FROM {{leafen_sso_connection_administrators}}
		WHERE [[user_id]] = {:userId} ORDER BY [[connection_id]]`).Bind(dbx.Params{"userId": userID}).Column(&held)
	return held, err
}

// readSSOAuthority is who a person is to the server's sign-in; neither an
// administrator nor a connection's administrator holds nothing.
func readSSOAuthority(app core.App, userID string) (ssoAuthority, error) {
	administrator, err := isAdministrator(app, userID)
	if err != nil || administrator {
		return ssoAuthority{PrincipalID: userID, Administrator: administrator}, err
	}
	held, err := ssoConnectionsAdministeredBy(app, userID)
	return ssoAuthority{PrincipalID: userID, Connections: held}, err
}

// ssoAuthorityOfRequest is the authority a call is made with, or false once
// it answered why not: a person who holds no connection is told, as a
// person who isn't the server's administrator is, that there is nothing.
func ssoAuthorityOfRequest(event *core.RequestEvent) (ssoAuthority, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return ssoAuthority{}, false
	}
	authority, err := readSSOAuthority(event.App, user.Id)
	if err != nil {
		_ = apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't check administrator permission.", err)
		return ssoAuthority{}, false
	}
	if !authority.Administrator && len(authority.Connections) == 0 {
		_ = apiError(event, http.StatusNotFound, errorCodeAdministratorNotFound, "Administrator settings not found.")
		return ssoAuthority{}, false
	}
	return authority, true
}

// auditSSOConnectionChange runs a sign-in administration route and keeps a
// line of a change that went through in the server's audit log, by the
// person who made it — the server's administrator or a connection's.
func auditSSOConnectionChange(event *core.RequestEvent, method, path string) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	return auditAdministratorChange(event, user, method, path)
}

// ssoProtectedAccountSQL is true of an account, the second expression, that
// the connection the first names never reaches: a server administrator
// (the server's owner among them), an administrator of the connection, or
// the owner of an organization that is home to the connection's people
// (ssoHomeOrganizationsSQL). Neither its directory nor its administrators
// turn such a person off, suspend, delete, sign out or change them — a
// broken identity provider or a connection's administrator never shuts out
// those who can fix the sign-in or who own where its people work — and a
// person the directory turned off before they became one is not held by it.
func ssoProtectedAccountSQL(connection, user string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_administrators}} [[kept_admin]] WHERE [[kept_admin]].[[user_id]] = ` + user + `)
		OR EXISTS (SELECT 1 FROM {{leafen_sso_connection_administrators}} [[kept_manager]]
			WHERE [[kept_manager]].[[connection_id]] = ` + connection + ` AND [[kept_manager]].[[user_id]] = ` + user + `)
		OR EXISTS (SELECT 1 FROM {{leafen_organizations}} [[kept_owner]]
			WHERE [[kept_owner]].[[owner]] = ` + user + ` AND [[kept_owner]].[[id]] IN (` + ssoHomeOrganizationsSQL(connection) + `)))`
}

// ssoAccountProtected is ssoProtectedAccountSQL for one account and connection.
func ssoAccountProtected(app core.App, connectionID, userID string) (bool, error) {
	var protected bool
	err := app.DB().NewQuery(`SELECT ` + ssoProtectedAccountSQL("{:connectionId}", "{:userId}")).
		Bind(dbx.Params{"connectionId": connectionID, "userId": userID}).Row(&protected)
	return protected, err
}

// ssoConnectionDomainsSQL selects the verified domains of the connection
// the expression names.
func ssoConnectionDomainsSQL(connection string) string {
	return `SELECT [[sso_domain]].[[domain]] FROM {{leafen_server_domains}} [[sso_domain]]
		WHERE [[sso_domain]].[[connection_id]] = ` + connection + ` AND [[sso_domain]].[[status]] = 'verified'`
}

// serverVerifiedDomainsSQL selects the domains on the server's verified
// list, whichever connection holds each or none: an address on one is the
// company's own, which the documents' rules on managed people reach.
func serverVerifiedDomainsSQL() string {
	return `SELECT [[sso_domain]].[[domain]] FROM {{leafen_server_domains}} [[sso_domain]]
		WHERE [[sso_domain]].[[status]] = 'verified'`
}

// organizationCompanyGroupSQL is true of a company group the first
// expression names that the organization the second names uses: one with
// someone on its list who is an active member there. A connection points at
// no organization, so the documents read its groups through their own
// memberships, and each organization sees on a group only its own members.
// A guest brings none: someone from another company a page was shared with
// would show the organization what their company calls its groups.
func organizationCompanyGroupSQL(group, organization string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_company_group_members}} [[used_link]]
		JOIN {{leafen_company_groups}} [[used_group]] ON [[used_group]].[[id]] = [[used_link]].[[group_id]]
			AND [[used_group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL("[[used_link]]", "[[used_group]]") + `
		JOIN {{leafen_organization_memberships}} [[used_membership]] ON [[used_membership]].[[user]] = [[used_link]].[[user_id]]
			AND [[used_membership]].[[status]] = 'active' AND [[used_membership]].[[role]] != 'guest'
		WHERE [[used_link]].[[group_id]] = ` + group + ` AND [[used_membership]].[[organization]] = ` + organization + `)`
}

// companyPeopleChanged tells each organization the accounts are active
// members of that what a connection keeps of them changed — a directory
// turned one off or a company group's list moved: its policy's version moves
// on, so open screens read their access again, and an app given to a group
// follows who is in it. groups are the company groups the change put them on
// or took them off, or took away with them on it: the databases those
// groups' shares and rules reach in the accounts' workspaces read again.
// A change of what someone is called or where their mail goes names none,
// as it changes no one's access there.
func companyPeopleChanged(app core.App, userIDs, groups []string, now int64) error {
	if len(userIDs) == 0 {
		return nil
	}
	encoded, _ := json.Marshal(userIDs)
	organizations := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[organization]] FROM {{leafen_organization_memberships}}
		WHERE [[status]] = 'active' AND [[user]] IN (SELECT [[value]] FROM json_each({:users}))
		ORDER BY [[organization]]`).Bind(dbx.Params{"users": string(encoded)}).Column(&organizations); err != nil {
		return err
	}
	for _, organizationID := range organizations {
		if err := bumpOrganizationPolicy(app, organizationID, now); err != nil {
			return err
		}
		if err := announceCompanyGroupsChange(app, organizationID, groups, userIDs); err != nil {
			return err
		}
		appsChangedWithPeople(app, organizationID)
	}
	return nil
}

// companyGroupsOfPeople are the company groups whose lists in use have the
// accounts on them: those a change of their own standing — a directory
// turning one off or on — moves them in, wherever they are.
func companyGroupsOfPeople(app core.App, userIDs []string) ([]string, error) {
	groups := []string{}
	encoded, err := json.Marshal(userIDs)
	if err != nil || len(userIDs) == 0 {
		return groups, err
	}
	err = app.DB().NewQuery(`SELECT DISTINCT [[seat]].[[group_id]] FROM {{leafen_company_group_members}} [[seat]]
		JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[seat]].[[group_id]]
			AND [[group]].[[active_generation]] = [[seat]].[[generation]] AND [[group]].[[deleted_at]] = 0
		WHERE [[seat]].[[user_id]] IN (SELECT [[value]] FROM json_each({:users}))
		ORDER BY 1`).Bind(dbx.Params{"users": string(encoded)}).Column(&groups)
	return groups, err
}

// createSSOConnection makes a connection by name. It points at no app's
// organization: each app lets the people it signs in join by its own ways.
func createSSOConnection(app core.App, actorID, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return "", errSSOConnectionNameInvalid
	}
	id := core.GenerateDefaultRandomId()
	now := time.Now().UTC().UnixMilli()
	_, err := app.DB().Insert(ssoConnectionsTable, dbx.Params{
		"id": id, "name": name, "revision": 1, "created_by": actorID, "created_at": now, "updated_at": now,
	}).Execute()
	return id, err
}

var errSSOConnectionNameInvalid = errors.New(errorCodeSSOConnectionNameInvalid)
