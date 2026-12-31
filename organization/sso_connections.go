package organization

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The server's SSO connections (internal/app/sso_connections_schema.go):
// each signs in its people through its SAML or OIDC provider and takes its
// directory's people and groups over SCIM. The server's
// administrator makes, names and takes away connections and chooses the
// people who administer one; they and its administrators keep its settings.
// A connection points at no app's organization. The server's audit log
// keeps what is done to a connection's people, and each change by its route
// (internal/app/route_classes.go).

// ssoConnectionAccess is who acts on a connection.
type ssoConnectionAccess struct {
	ConnectionID  string
	PrincipalID   string
	Administrator bool
}

func registerSSOConnectionRoutes(event *core.ServeEvent) {
	event.Router.GET(leafen.APIRoot+leafen.SSOManagementSnapshotPath, getSSOManagementSnapshot)
	event.Router.POST(leafen.APIRoot+"/admin/sso/connections", createSSOConnectionRoute)
	event.Router.PATCH(leafen.APIRoot+"/admin/sso/connections/{connectionId}", renameSSOConnectionRoute)
	event.Router.DELETE(leafen.APIRoot+"/admin/sso/connections/{connectionId}", deleteSSOConnectionRoute)
	event.Router.PUT(leafen.APIRoot+"/admin/sso/connections/{connectionId}/administrators", setSSOConnectionAdministratorsRoute)
	event.Router.POST(leafen.APIRoot+"/admin/sso/notices/{noticeId}/dismiss", dismissSSONoticeRoute)
	registerServerDomainRoutes(event)
	registerCompanyGroupRoutes(event)
	registerConnectionGroupsClaimRoutes(event)
}

// authorizeSSOConnection is the access a call has to the connection its path
// names, or false once it answered why not: a connection the person doesn't
// hold is answered as one that isn't there.
func authorizeSSOConnection(event *core.RequestEvent) (ssoConnectionAccess, bool) {
	authority, ok := leafen.SSOAuthorityOfRequest(event)
	if !ok {
		return ssoConnectionAccess{}, false
	}
	connectionID := strings.TrimSpace(event.Request.PathValue("connectionId"))
	access, err := ssoAccessTo(event.App, authority, connectionID)
	if err != nil {
		_ = ssoAPIError(event, err, "authorize")
		return ssoConnectionAccess{}, false
	}
	return access, true
}

// ssoAccessTo is an authority's access to a connection.
func ssoAccessTo(app core.App, authority leafen.SSOAuthority, connectionID string) (ssoConnectionAccess, error) {
	if connectionID == "" || !authority.Holds(connectionID) {
		return ssoConnectionAccess{}, leafen.ErrSSOConnectionNotHeld
	}
	if err := requireSSOConnection(app, connectionID); err != nil {
		return ssoConnectionAccess{}, err
	}
	return ssoConnectionAccess{
		ConnectionID: connectionID, PrincipalID: authority.PrincipalID, Administrator: authority.Administrator,
	}, nil
}

// recordConnectionAudit keeps a line of a change to a connection or its
// people in the server's audit log: the action, the connection it was
// done in and what it was done to. A line kept by the person whose route
// made the change stands for that route's own line.
func recordConnectionAudit(app core.App, connectionID, actorID, action, targetType, targetID string, _ map[string]any) error {
	return leafen.InsertServerAuditLine(app, actorID, "sso."+strings.TrimPrefix(action, "organization."),
		connectionID, targetType+":"+targetID)
}

func getSSOManagementSnapshot(event *core.RequestEvent) error {
	authority, ok := leafen.SSOAuthorityOfRequest(event)
	if !ok {
		return nil
	}
	response, err := loadSSOManagementSnapshot(event.App, authority)
	if err != nil {
		return ssoAPIError(event, err, "snapshot-read")
	}
	for index := range response.Connections {
		connection := &response.Connections[index]
		fillSAMLServiceOrigins(event.App, event.Request, connection.Provider)
		connection.OIDCRedirectURI = oidcReturnAddress(event, connection.ID, connection.OIDC)
		if connection.OIDC != nil {
			fillOIDCReturn(event, connection.OIDC.ID, connection.OIDC)
		}
	}
	return event.JSON(http.StatusOK, response)
}

func loadSSOManagementSnapshot(app core.App, authority leafen.SSOAuthority) (leafen.SSOManagementSnapshotResponse, error) {
	response := leafen.SSOManagementSnapshotResponse{
		Administrator: authority.Administrator, Connections: []leafen.SSOConnectionResponse{},
		Domains: []leafen.ServerDomainResponse{}, Notices: []leafen.SSONoticeResponse{},
	}
	scope := dbx.Params{"ssoScope": authority.ScopeJSON()}
	// It only reads: in a read snapshot of its own, beside a write in
	// progress rather than behind it on the one write connection.
	err := leafen.RunReadSnapshot(context.Background(), app, func(txApp core.App) error {
		connections := []struct {
			ID       string `db:"id"`
			Name     string `db:"name"`
			Revision int    `db:"revision"`
		}{}
		if err := txApp.DB().NewQuery(`SELECT [[connection]].[[id]], [[connection]].[[name]], [[connection]].[[revision]]
			FROM {{leafen_sso_connections}} [[connection]]
			WHERE ` + leafen.SSOConnectionRowSQL("[[connection]].[[id]]") + ` AND ` + leafen.SSOScopeSQL("[[connection]].[[id]]") + `
			ORDER BY lower([[connection]].[[name]]), [[connection]].[[id]]`).Bind(scope).All(&connections); err != nil {
			return err
		}
		for _, row := range connections {
			connection := leafen.SSOConnectionResponse{
				ID: row.ID, Name: row.Name, Revision: row.Revision,
				Administrators: []leafen.SSOConnectionAdministratorResponse{},
			}
			provider, err := loadStoredSAMLProviderByConnection(txApp, row.ID)
			if err == nil {
				public := publicSAMLProviderResponse(provider)
				connection.Provider = &public
			} else if !errors.Is(err, errSAMLProviderNotFound) {
				return err
			}
			if oidc, err := leafen.OIDCProviderOfConnection(txApp, row.ID); err == nil {
				public := publicOIDCProviderResponse(oidc)
				connection.OIDC = &public
			} else if !errors.Is(err, leafen.ErrAuthProviderNotFound) {
				return err
			}
			if connection.SCIM, err = loadSCIMConfigurationResponse(txApp, row.ID); err != nil {
				return err
			}
			if connection.GroupsClaim, err = leafen.SSOGroupsClaimOf(txApp, row.ID); err != nil {
				return err
			}
			if err := txApp.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], [[user]].[[email]]
				FROM {{leafen_sso_connection_administrators}} [[admin]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[admin]].[[user_id]]
				WHERE [[admin]].[[connection_id]] = {:id} ORDER BY lower([[user]].[[name]]), [[user]].[[id]]`).
				Bind(dbx.Params{"id": row.ID}).All(&connection.Administrators); err != nil {
				return err
			}
			if err := txApp.DB().NewQuery(`SELECT
					(SELECT COUNT(*) FROM {{users}} [[user]] WHERE [[user]].[[id]] IN (`+connectionManagedAccountsSQL("{:id}")+`)),
					(SELECT COUNT(*) FROM {{leafen_company_groups}} WHERE [[connection_id]] = {:id} AND [[deleted_at]] = 0)`).
				Bind(dbx.Params{"id": row.ID}).Row(&connection.ManagedPeople, &connection.CompanyGroups); err != nil {
				return err
			}
			if connection.AccountsByItAlone, err = leafen.AccountsByConnectionAlone(txApp, row.ID); err != nil {
				return err
			}
			response.Connections = append(response.Connections, connection)
		}
		domains := []storedServerDomain{}
		domainScope := "1 = 1"
		if !authority.Administrator {
			domainScope = leafen.SSOScopeSQL("[[connection_id]]")
		}
		if err := txApp.DB().NewQuery(`SELECT ` + storedServerDomainColumns + ` FROM {{leafen_server_domains}}
			WHERE ` + domainScope + ` ORDER BY [[domain]]`).Bind(scope).All(&domains); err != nil {
			return err
		}
		for _, domain := range domains {
			response.Domains = append(response.Domains, serverDomainResponse(domain))
		}
		return txApp.DB().NewQuery(`SELECT [[id]], [[connection_id]], [[kind]], [[domain]], [[other_name]], [[created_at]]
			FROM {{leafen_sso_connection_notices}}
			WHERE [[dismissed_at]] = 0 AND ` + leafen.SSOScopeSQL("[[connection_id]]") + `
			ORDER BY [[created_at]], [[id]]`).Bind(scope).All(&response.Notices)
	})
	return response, err
}

// connectionManagedAccountsSQL selects the accounts with an address on a
// verified domain of the connection named: read from the addresses, once,
// rather than an address lookup for every account of the server.
func connectionManagedAccountsSQL(connection string) string {
	return `SELECT [[managed_email]].[[user_id]] FROM {{leafen_account_emails}} [[managed_email]]
		WHERE lower(substr([[managed_email]].[[email]], instr([[managed_email]].[[email]], '@') + 1)) IN (` +
		leafen.SSOConnectionDomainsSQL(connection) + `)`
}

// connectionManagedDomainSQL is true of the account the expression names
// when an address of theirs is on a verified domain of the connection named.
func connectionManagedDomainSQL(connection, user string) string {
	return leafen.SSOConnectionDomainsSQL(connection) + ` AND [[sso_domain]].[[domain]] IN (` + leafen.ManagedAccountDomainSQL(user) + `)`
}

func createSSOConnectionRoute(event *core.RequestEvent) error {
	user, _ := leafen.AuthenticatedUser(event)
	input := leafen.SSOConnectionInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, leafen.ErrSSOConnectionNameInvalid, "connection-bind")
	}
	// A request without what it needs is told which (internal/app/api_missing_input.go).
	if strings.TrimSpace(input.Name) == "" {
		return leafen.RefuseMissingInput(event, leafen.ErrorCodeSSOConnectionNameInvalid, "name", ssoConnectionNameTakes)
	}
	id, err := leafen.CreateSSOConnection(event.App, user.Id, input.Name)
	if err != nil {
		return ssoAPIError(event, err, "connection-create")
	}
	authority, err := leafen.ReadSSOAuthority(event.App, user.Id)
	if err != nil {
		return ssoAPIError(event, err, "connection-reread")
	}
	snapshot, err := loadSSOManagementSnapshot(event.App, authority)
	if err != nil {
		return ssoAPIError(event, err, "connection-reread")
	}
	for _, connection := range snapshot.Connections {
		if connection.ID == id {
			connection.OIDCRedirectURI = oidcReturnAddress(event, id, nil)
			return event.JSON(http.StatusCreated, connection)
		}
	}
	return ssoAPIError(event, leafen.ErrSSOConnectionNotHeld, "connection-reread")
}

func renameSSOConnectionRoute(event *core.RequestEvent) error {
	connectionID := strings.TrimSpace(event.Request.PathValue("connectionId"))
	input := leafen.SSOConnectionInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, leafen.ErrSSOConnectionNameInvalid, "rename-bind")
	}
	if strings.TrimSpace(input.Name) == "" {
		return leafen.RefuseMissingInput(event, leafen.ErrorCodeSSOConnectionNameInvalid, "name", ssoConnectionNameTakes)
	}
	name := strings.TrimSpace(input.Name)
	if len([]rune(name)) > 100 {
		return ssoAPIError(event, leafen.ErrSSOConnectionNameInvalid, "rename-name")
	}
	result, err := event.App.DB().NewQuery(`UPDATE {{leafen_sso_connections}}
		SET [[name]] = {:name}, [[revision]] = [[revision]] + 1, [[updated_at]] = {:now}
		WHERE [[id]] = {:id} AND [[name]] != {:name} AND ` + leafen.SSOConnectionRowSQL("[[id]]")).Bind(dbx.Params{
		"name": name, "now": time.Now().UTC().UnixMilli(), "id": connectionID,
	}).Execute()
	if err != nil {
		return ssoAPIError(event, err, "rename-write")
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		if err := requireSSOConnection(event.App, connectionID); err != nil {
			return ssoAPIError(event, err, "rename-read")
		}
		leafen.AdministratorRequestChangedNothing(event)
	}
	return event.JSON(http.StatusOK, map[string]string{"id": connectionID, "name": name})
}

// deleteSSOConnectionRoute takes a connection away with its login and SCIM
// settings, its directory's people and groups and its rules for managed
// people; its domains stay on the server's list, verified, with no
// connection, and the people it signed in keep their accounts and what each
// app let them into. What it decided about its people stays: its
// suspensions and scheduled deletions (sso_managed_user_suspensions_kept_schema.go in internal/app), and the people its
// directory turned off — out of its reach aside — become suspensions of
// its own, by the administrator deleting it, so no one it kept out signs in
// again; the server's administrators lift them in Managed accounts.
func deleteSSOConnectionRoute(event *core.RequestEvent) error {
	user, _ := leafen.AuthenticatedUser(event)
	connectionID := strings.TrimSpace(event.Request.PathValue("connectionId"))
	remove := func(txApp core.App) error {
		if err := requireSSOConnection(txApp, connectionID); err != nil {
			return err
		}
		people, err := companyGroupsPeople(txApp, "[[group]].[[connection_id]]", connectionID)
		if err != nil {
			return err
		}
		groups := []string{}
		if err := txApp.DB().NewQuery(`SELECT [[id]] FROM {{leafen_company_groups}} WHERE [[connection_id]] = {:id} AND [[deleted_at]] = 0`).
			Bind(dbx.Params{"id": connectionID}).Column(&groups); err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`INSERT INTO {{leafen_managed_user_suspensions}}
				([[connection_id]], [[user_id]], [[suspended_by]], [[suspended_at]])
			SELECT [[turned_off]].[[connection_id]], [[turned_off]].[[user_id]], {:actorId}, {:now}
			FROM {{leafen_sso_people}} [[turned_off]]
			WHERE [[turned_off]].[[connection_id]] = {:id} AND [[turned_off]].[[active]] = 0
				AND NOT ` + leafen.SSOProtectedAccountSQL("[[turned_off]].[[connection_id]]", "[[turned_off]].[[user_id]]") + `
			ON CONFLICT ([[connection_id]], [[user_id]]) DO NOTHING`).Bind(dbx.Params{
			"id": connectionID, "actorId": user.Id, "now": time.Now().UTC().UnixMilli(),
		}).Execute(); err != nil {
			return err
		}
		// The accounts it made that no other connection lets in are let go.
		if err := leafen.LetGoOfConnectionAccounts(txApp, connectionID); err != nil {
			return err
		}
		result, err := txApp.DB().Delete(leafen.SSOConnectionsTable, dbx.HashExp{"id": connectionID}).Execute()
		if err != nil {
			return err
		}
		if changed, _ := result.RowsAffected(); changed != 1 {
			return leafen.ErrSSOConnectionNotHeld
		}
		// Its groups went with it.
		now := time.Now().UTC().UnixMilli()
		for _, group := range groups {
			if err := leafen.RecordCompanyGroupChange(txApp, leafen.CompanyGroupChange{GroupID: group, ConnectionID: connectionID,
				Change: leafen.CompanyGroupDeleted, Source: leafen.CompanyGroupChangeByAdmin, ActorID: user.Id}, now); err != nil {
				return err
			}
		}
		return leafen.CompanyPeopleChanged(txApp, people, groups, now)
	}
	// A company's people log in by it: a key's call asks its person
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, remove); err != nil {
		return ssoAPIError(event, err, "delete-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	if err := event.App.RunInTransaction(remove); err != nil {
		return ssoAPIError(event, err, "delete-write")
	}
	return event.NoContent(http.StatusNoContent)
}

// setSSOConnectionAdministratorsRoute makes the connection's administrators
// what the save asks: the people named by email and no one else, or those it
// puts on and takes off, the rest staying as they are (emailListEdit). A list
// with lines that aren't accounts on the server is refused naming each
// (connectionEmailAccounts).
func setSSOConnectionAdministratorsRoute(event *core.RequestEvent) error {
	user, _ := leafen.AuthenticatedUser(event)
	connectionID := strings.TrimSpace(event.Request.PathValue("connectionId"))
	input := leafen.SSOConnectionAdministratorsInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, errSSOAdministratorInvalid, "administrators-bind")
	}
	// The whole list, [] for none — one left out takes no one away — or the
	// lines to change.
	if input.Emails == nil && input.Add == nil && input.Remove == nil {
		return leafen.RefuseMissingInput(event, leafen.ErrorCodeSSOAdministratorInvalid, "emails",
			emailListEditTakes("the administrators"))
	}
	if input.Emails != nil && (input.Add != nil || input.Remove != nil) {
		return refuseEmailListEditBoth(event, leafen.ErrorCodeSSOAdministratorInvalid)
	}
	administrators := []leafen.SSOConnectionAdministratorResponse{}
	err := requireSSOConnection(event.App, connectionID)
	edit := emailListEdit{}
	if err == nil {
		edit, err = readEmailListEdit(event.App, emailListEditInput{Emails: input.Emails, Add: input.Add, Remove: input.Remove},
			"", leafen.ErrorCodeSSOAdministratorInvalid, administratorsRule)
	}
	if err != nil {
		return ssoAPIError(event, err, "administrators-read")
	}
	// [] for none, never null, which would take no one off. A whole list
	// takes off whoever it leaves out; lines to change, those they take off.
	joining, _ := json.Marshal(slices.AppendSeq([]string{}, maps.Keys(edit.joining())))
	leaving, _ := json.Marshal(edit.leaving())
	goes := `[[user_id]] IN (SELECT [[value]] FROM json_each({:leaving}))`
	if edit.whole != nil {
		goes = `[[user_id]] NOT IN (SELECT [[value]] FROM json_each({:joining}))`
	}
	change := func(txApp core.App) error {
		administrators = []leafen.SSOConnectionAdministratorResponse{}
		if err := requireSSOConnection(txApp, connectionID); err != nil {
			return err
		}
		// Those who stay keep when and by whom they were made administrators.
		for _, statement := range []string{
			`DELETE FROM {{leafen_sso_connection_administrators}} WHERE [[connection_id]] = {:id} AND ` + goes,
			`INSERT INTO {{leafen_sso_connection_administrators}} ([[connection_id]], [[user_id]], [[created_by]], [[created_at]])
				SELECT {:id}, [[user]].[[id]], {:actorId}, {:now} FROM json_each({:joining}) [[listed]]
				CROSS JOIN {{users}} [[user]] ON [[user]].[[id]] = [[listed]].[[value]]
				WHERE TRUE ON CONFLICT ([[connection_id]], [[user_id]]) DO NOTHING`,
		} {
			if _, err := txApp.DB().NewQuery(statement).Bind(dbx.Params{
				"id": connectionID, "joining": string(joining), "leaving": string(leaving), "actorId": user.Id, "now": time.Now().UTC().UnixMilli(),
			}).Execute(); err != nil {
				return err
			}
		}
		return txApp.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], [[user]].[[email]]
			FROM {{leafen_sso_connection_administrators}} [[admin]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[admin]].[[user_id]]
			WHERE [[admin]].[[connection_id]] = {:id} ORDER BY lower([[user]].[[name]]), [[user]].[[id]]`).
			Bind(dbx.Params{"id": connectionID}).All(&administrators)
	}
	// Whom a connection's logins and people are in the hands of: a key's call
	// asks its person every time (internal/app/user_key_acting_ask.go), but
	// to take off someone who isn't on it, which is refused.
	if err := leafen.RehearseBeforeAsking(event, func(txApp core.App) error {
		if err := refuseNotSSOAdministrators(txApp, connectionID, input.Remove); err != nil {
			return err
		}
		return change(txApp)
	}); err != nil {
		return ssoAPIError(event, err, "administrators-write")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	if err := event.App.RunInTransaction(change); err != nil {
		return ssoAPIError(event, err, "administrators-write")
	}
	return event.JSON(http.StatusOK, map[string]any{"administrators": administrators})
}

func dismissSSONoticeRoute(event *core.RequestEvent) error {
	result, err := event.App.DB().NewQuery(`UPDATE {{leafen_sso_connection_notices}} SET [[dismissed_at]] = {:now}
		WHERE [[id]] = {:id} AND [[dismissed_at]] = 0`).Bind(dbx.Params{
		"now": time.Now().UTC().UnixMilli(), "id": strings.TrimSpace(event.Request.PathValue("noticeId")),
	}).Execute()
	if err != nil {
		return ssoAPIError(event, err, "notice-dismiss")
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		leafen.AdministratorRequestChangedNothing(event)
	}
	return event.NoContent(http.StatusNoContent)
}

var errSSOAdministratorInvalid = errors.New(leafen.ErrorCodeSSOAdministratorInvalid)

// ssoConnectionNameTakes is what a connection's name takes, as a request
// without one is told.
const ssoConnectionNameTakes = "the connection's name, 1 to 100 characters."

func ssoAPIError(event *core.RequestEvent, err error, stage string) error {
	status, code, message := http.StatusServiceUnavailable, leafen.ErrorCodeSAMLUnavailable, "Couldn't change the server's login settings."
	var refusal *samlRefusal
	var lines *emailListRefusal
	switch {
	case errors.As(err, &lines):
		return lines.answer(event, stage)
	case errors.As(err, &refusal):
		status, code, message = http.StatusBadRequest, refusal.code, refusal.message
	case errors.Is(err, leafen.ErrSSOConnectionNotHeld):
		status, code, message = http.StatusNotFound, leafen.ErrorCodeSSOConnectionNotFound,
			"Check connectionId: no SSO connection you administer has it. GET /admin/sso lists them."
	case errors.Is(err, leafen.ErrSSOConnectionNameInvalid):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeSSOConnectionNameInvalid, "Give the connection a name of 1 to 100 characters."
	case errors.Is(err, errServerDomainInvalid):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeSSODomainInvalid, "The domain isn't a domain name, such as example.com."
	case errors.Is(err, errServerDomainTaken):
		status, code, message = http.StatusConflict, leafen.ErrorCodeSSODomainTaken,
			"Another SSO connection holds this domain: its people log in through one connection. Move it with PATCH /admin/sso/domains/{domain}."
	case errors.Is(err, errServerDomainNotFound):
		status, code, message = http.StatusNotFound, leafen.ErrorCodeSSODomainNotFound, "The server's domain list has no such domain."
	case errors.Is(err, errSSOAdministratorInvalid):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeSSOAdministratorInvalid,
			"Check emails: give the administrators as a list of emails. "+administratorsRule
	case errors.Is(err, leafen.ErrSAMLConfigurationInvalid):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeSAMLConfigurationInvalid, samlSettingsMessage(err)
	case errors.Is(err, errCompanyGroupNotFound):
		status, code, message = http.StatusNotFound, leafen.ErrorCodeCompanyGroupNotFound, "No company group you administer has this ID."
	case errors.Is(err, errCompanyGroupNameInvalid):
		status, code, message = http.StatusBadRequest, leafen.ErrorCodeCompanyGroupNameInvalid, "Give the group a name of 1 to 100 characters."
	case errors.Is(err, errCompanyGroupNameTaken):
		status, code, message = http.StatusConflict, leafen.ErrorCodeCompanyGroupNameTaken, "Another group beside it has this name: the groups of one connection, or the server's own, each have their own."
	case errors.Is(err, errCompanyGroupDirectoryOwned):
		status, code, message = http.StatusConflict, leafen.ErrorCodeCompanyGroupDirectoryOwned,
			"The identity provider keeps this group and its people; change them there."
	case strings.Contains(err.Error(), leafen.ErrorCodeSSODomainVerificationFailed):
		status, code, message = http.StatusConflict, leafen.ErrorCodeSSODomainVerificationFailed, "Domain verification record not found."
	}
	return leafen.APIErrorWithCause(event, status, code, message, "sso_connections", stage, code, err)
}
