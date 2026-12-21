package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The documents' own way in for single sign-on's newcomers: an
// organization names, for a domain on the server's verified list, the
// workspace that someone of that domain joins as a member when the server
// first makes their account through single sign-on — at their first
// sign-in through it, or when a connection's directory sends them. Sign-in itself is
// the server's (sso_connections.go) and points at no organization; this is
// the place in "신원" where the organization's "계정 자동 생성" landed new
// people in its linked workspace, and joining that workspace makes them a
// member of its organization as any workspace's member is.
//
// A domain's newcomers are the people of the connection holding it, so an
// organization names where they land only for a domain whose sign-in is
// its own (ssoArrivalNamable): the connection was moved from it — it had
// verified the domain before sign-in moved to the server — or the person
// naming keeps that sign-in, as the server's administrator or the
// connection's. Anyone else would take another company's newcomers, or
// their own company's, into a workspace of theirs, and make it those
// people's own against the company's rules on outside workspaces.
//
// "신원" reads the server's sign-in from here as well: the verified domains
// and whether a connection signs each in, which a workspace's owners and
// the organization's identity administrators see, the latter with the
// workspace each domain's newcomers join and the domains they may name it for.

const (
	workspaceSSOArrivalsTable     = "leafen_workspace_sso_arrivals"
	workspaceServerSignInPath     = "/workspaces/{workspaceId}/server-sign-in"
	workspaceSSOArrivalPath       = "/workspaces/{workspaceId}/server-sign-in/arrivals/{domain}"
	errorCodeSSOArrivalInvalid    = "LEAFEN_SSO_ARRIVAL_INVALID"
	errorCodeSSOArrivalNotHeld    = "LEAFEN_SSO_ARRIVAL_DOMAIN_NOT_HELD"
	ssoArrivalVia                 = "sso"
	workspaceSSOArrivalsMaxPerOrg = 200
)

// workspaceSSOArrivalsSchema makes the table of the workspaces a verified
// domain's single sign-on newcomers join, each pair once.
var workspaceSSOArrivalsSchema = []string{
	`CREATE TABLE {{leafen_workspace_sso_arrivals}} (
		[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
		[[domain]] TEXT NOT NULL CHECK (length([[domain]]) BETWEEN 1 AND 253),
		[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
		PRIMARY KEY ([[workspace_id]], [[domain]])
	)`,
	`CREATE INDEX [[idx_leafen_workspace_sso_arrivals_domain]] ON {{leafen_workspace_sso_arrivals}} ([[domain]], [[workspace_id]])`,
}

var (
	errSSOArrivalInvalid = errors.New(errorCodeSSOArrivalInvalid)
	errSSOArrivalNotHeld = errors.New(errorCodeSSOArrivalNotHeld)
)

// ssoArrivalNamable says whether a person, for an organization, may name
// where the newcomers of a verified domain the connection given holds land:
// the connection was moved from that organization, or the person keeps
// the domain's sign-in — the server's administrator, or an administrator
// of that connection. A domain no connection holds has no newcomers but
// the server administrator's.
func ssoArrivalNamable(authority ssoAuthority, organizationID, connectionID string) bool {
	if authority.Administrator {
		return true
	}
	return connectionID != "" && (connectionID == organizationID || authority.Holds(connectionID))
}

// joinSSOArrivalWorkspaces makes someone whose account single sign-on just
// made a member of the workspaces their organization names for their
// email's domain, while that domain is on the server's verified list and
// the workspace isn't being deleted.
func joinSSOArrivalWorkspaces(app core.App, userID, email string) error {
	domain := emailDomain(email)
	if domain == "" {
		return nil
	}
	workspaces := []struct {
		ID           string `db:"id"`
		Organization string `db:"organization"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[workspace]].[[id]], [[workspace]].[[organization]]
		FROM {{leafen_workspace_sso_arrivals}} [[arrival]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[arrival]].[[workspace_id]]
		WHERE [[arrival]].[[domain]] = {:domain} AND COALESCE([[workspace]].[[deletion_job_id]], '') = ''
			AND EXISTS (SELECT 1 FROM {{leafen_server_domains}} [[verified]]
				WHERE [[verified]].[[domain]] = [[arrival]].[[domain]] AND [[verified]].[[status]] = 'verified')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[membership]]
				WHERE [[membership]].[[workspace_id]] = [[workspace]].[[id]] AND [[membership]].[[user_id]] = {:userId})
		ORDER BY [[workspace]].[[id]]`).Bind(dbx.Params{"domain": domain, "userId": userID}).All(&workspaces); err != nil {
		return err
	}
	for _, workspace := range workspaces {
		if _, err := addWorkspaceMember(app, workspace.ID, workspace.Organization, userID, userID,
			time.Now().UTC().UnixMilli(), map[string]any{"via": ssoArrivalVia}); err != nil {
			return err
		}
	}
	return nil
}

// The home of a connection's people in the documents: the organizations
// naming where a verified domain of the connection lands its single sign-on
// newcomers, and the organization the connection was moved from, whose id
// it kept — the one that had verified those domains, so an organization
// that kept its people to its own workspaces before the move goes on
// keeping them. A workspace of any other organization is external to them.
func ssoHomeOrganizationsSQL(connection string) string {
	return `SELECT [[home_workspace]].[[organization]] FROM {{leafen_workspace_sso_arrivals}} [[home_arrival]]
		JOIN {{leafen_workspaces}} [[home_workspace]] ON [[home_workspace]].[[id]] = [[home_arrival]].[[workspace_id]]
		JOIN {{leafen_server_domains}} [[home_domain]] ON [[home_domain]].[[domain]] = [[home_arrival]].[[domain]]
			AND [[home_domain]].[[status]] = 'verified'
		WHERE [[home_domain]].[[connection_id]] = ` + connection + `
		UNION SELECT [[home_moved]].[[id]] FROM {{leafen_organizations}} [[home_moved]] WHERE [[home_moved]].[[id]] = ` + connection
}

// ssoExternalWorkspaceSQL is true of a workspace, by the organization the
// first expression names, that is external to the people of the connection
// the second names (ssoHomeOrganizationsSQL): what their managed people's
// lists mark external and what "외부 워크스페이스에서 제거" takes them out
// of. Where they have no home, no workspace is.
func ssoExternalWorkspaceSQL(organization, connection string) string {
	home := ssoHomeOrganizationsSQL(connection)
	return `(EXISTS (` + home + `) AND ` + organization + ` NOT IN (` + home + `))`
}

// ssoExternalJoinSQL is true of a workspace, by its organization, that the
// person the third expression names joins as an external one, where their
// connection keeps them to their own. A connection with a home
// (ssoHomeOrganizationsSQL) — the organization it was moved from, or one
// landing its domains' newcomers — keeps them to that home alone, as the
// organization that verified their domain kept them before the move, other
// organizations they are a member of included. A connection with neither
// keeps them to the organizations they are a member of (not a guest), and one
// who has no membership yet may join their first.
func ssoExternalJoinSQL(organization, connection, user string) string {
	home := ssoHomeOrganizationsSQL(connection)
	member := `SELECT [[home_membership]].[[organization]] FROM {{leafen_organization_memberships}} [[home_membership]]
		WHERE [[home_membership]].[[user]] = ` + user + ` AND [[home_membership]].[[status]] = 'active'
			AND [[home_membership]].[[role]] != 'guest'`
	return `(CASE WHEN EXISTS (` + home + `) THEN ` + organization + ` NOT IN (` + home + `)
		ELSE EXISTS (` + member + `) AND ` + organization + ` NOT IN (` + member + `) END)`
}

func registerSSOArrivalRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+workspaceServerSignInPath, readWorkspaceServerSignIn)
	event.Router.PUT(apiRoot+workspaceSSOArrivalPath, setWorkspaceSSOArrival)
}

// serverSignInReader is who reads "신원"'s server sign-in for a workspace:
// its owners, and its organization's identity administrators, who also
// name where newcomers land.
type serverSignInReader struct {
	WorkspaceID    string
	OrganizationID string
	PrincipalID    string
	Manage         bool
}

func authorizeServerSignInReader(event *core.RequestEvent, manage bool) (serverSignInReader, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return serverSignInReader{}, false
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	workspace, err := event.App.FindRecordById(workspacesCollection, workspaceID)
	if err == nil && workspace.GetString("deletion_job_id") != "" {
		err = permissionDenied()
	}
	reader := serverSignInReader{WorkspaceID: workspaceID, PrincipalID: user.Id}
	if err == nil {
		reader.OrganizationID = workspace.GetString("organization")
		_, identityErr := authorizeOrganization(event.App, user.Id, reader.OrganizationID, permissionOrganizationIdentityAdmin)
		switch {
		case identityErr == nil:
			reader.Manage = true
		case !isPermissionDenied(identityErr):
			err = identityErr
		case manage:
			err = identityErr
		default:
			_, err = authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceOwner)
		}
	}
	if err != nil {
		if isPermissionDenied(err) || errors.Is(err, sql.ErrNoRows) {
			_ = apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
		} else {
			_ = apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceNotFound,
				"Couldn't read the server's login settings.", "server_sign_in", "authorize", errorCodeWorkspaceNotFound, err)
		}
		return serverSignInReader{}, false
	}
	return reader, true
}

func readWorkspaceServerSignIn(event *core.RequestEvent) error {
	reader, ok := authorizeServerSignInReader(event, false)
	if !ok {
		return nil
	}
	response, err := loadServerSignInState(event.App, reader)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceNotFound,
			"Couldn't read the server's login settings.", "server_sign_in", "read", errorCodeWorkspaceNotFound, err)
	}
	return event.JSON(http.StatusOK, response)
}

func loadServerSignInState(app core.App, reader serverSignInReader) (serverSignInStateResponse, error) {
	response := serverSignInStateResponse{
		Domains: []serverSignInDomainResponse{}, CanManageArrivals: reader.Manage,
		Arrivals: []ssoArrivalResponse{}, Workspaces: []samlWorkspaceResponse{},
	}
	// It only reads: in a read snapshot of its own (read_snapshot.go).
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		domains := []struct {
			Domain     string `db:"domain"`
			Connection string `db:"connection_id"`
			SSO        bool   `db:"sso"`
			SCIM       bool   `db:"scim"`
		}{}
		if err := txApp.DB().NewQuery(`SELECT [[domain]].[[domain]], [[domain]].[[connection_id]],
				(EXISTS (SELECT 1 FROM {{leafen_saml_providers}} [[provider]]
					WHERE [[provider]].[[connection_id]] = [[domain]].[[connection_id]] AND [[provider]].[[enabled]] = 1)
				OR EXISTS (SELECT 1 FROM {{leafen_oidc_providers}} [[login]]
					WHERE [[login]].[[connection_id]] = [[domain]].[[connection_id]] AND [[login]].[[enabled]] = 1)) AS [[sso]],
				EXISTS (SELECT 1 FROM {{leafen_scim_settings}} [[scim]]
					WHERE [[scim]].[[connection_id]] = [[domain]].[[connection_id]] AND [[scim]].[[enabled]] = 1) AS [[scim]]
			FROM {{leafen_server_domains}} [[domain]]
			WHERE [[domain]].[[status]] = 'verified' ORDER BY [[domain]].[[domain]]`).All(&domains); err != nil {
			return err
		}
		authority := ssoAuthority{PrincipalID: reader.PrincipalID}
		if reader.Manage {
			var err error
			if authority, err = readSSOAuthority(txApp, reader.PrincipalID); err != nil {
				return err
			}
		}
		for _, domain := range domains {
			response.Domains = append(response.Domains, serverSignInDomainResponse{
				Domain: domain.Domain, SSO: domain.SSO, SCIM: domain.SCIM,
				CanNameArrival: reader.Manage && ssoArrivalNamable(authority, reader.OrganizationID, domain.Connection),
			})
		}
		if !reader.Manage {
			return nil
		}
		arrivals := []struct {
			Domain      string `db:"domain"`
			WorkspaceID string `db:"workspace_id"`
		}{}
		if err := txApp.DB().NewQuery(`SELECT [[arrival]].[[domain]], [[arrival]].[[workspace_id]]
			FROM {{leafen_workspace_sso_arrivals}} [[arrival]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[arrival]].[[workspace_id]]
			WHERE [[workspace]].[[organization]] = {:organization} AND COALESCE([[workspace]].[[deletion_job_id]], '') = ''
			ORDER BY [[arrival]].[[domain]], [[arrival]].[[workspace_id]] LIMIT {:limit}`).Bind(dbx.Params{
			"organization": reader.OrganizationID, "limit": workspaceSSOArrivalsMaxPerOrg,
		}).All(&arrivals); err != nil {
			return err
		}
		for _, arrival := range arrivals {
			response.Arrivals = append(response.Arrivals, ssoArrivalResponse{Domain: arrival.Domain, WorkspaceID: arrival.WorkspaceID})
		}
		workspaces, err := OrganizationWorkspaceSummaries(txApp, reader.OrganizationID)
		response.Workspaces = workspaces
		return err
	})
	return response, err
}

// setWorkspaceSSOArrival names the workspace of the organization that a
// verified domain's newcomers join, in place of the one named before, for a
// domain the person may name it for (ssoArrivalNamable); no workspace stops
// it, whoever named it.
func setWorkspaceSSOArrival(event *core.RequestEvent) error {
	reader, ok := authorizeServerSignInReader(event, true)
	if !ok {
		return nil
	}
	input := ssoArrivalInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeSSOArrivalInvalid, "Send workspaceId: a workspace of the organization, or \"\" for none.")
	}
	domain, err := normalizeOrganizationDomain(event.Request.PathValue("domain"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeSSOArrivalInvalid, "The domain isn't a domain name, such as example.com.")
	}
	target := strings.TrimSpace(input.WorkspaceID)
	err = event.App.RunInTransaction(func(txApp core.App) error {
		var connection string
		err := txApp.DB().NewQuery(`SELECT [[connection_id]] FROM {{leafen_server_domains}} WHERE [[domain]] = {:domain} AND [[status]] = 'verified'`).
			Bind(dbx.Params{"domain": domain}).Row(&connection)
		if errors.Is(err, sql.ErrNoRows) {
			return errSSOArrivalDomainNotFound
		}
		if err != nil {
			return err
		}
		if target != "" {
			authority, err := readSSOAuthority(txApp, reader.PrincipalID)
			if err != nil {
				return err
			}
			if !ssoArrivalNamable(authority, reader.OrganizationID, connection) {
				return errSSOArrivalNotHeld
			}
			open, err := OrganizationWorkspaceOpen(txApp, target, reader.OrganizationID)
			if err != nil {
				return err
			}
			if !open {
				return errSSOArrivalInvalid
			}
		}
		if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_workspace_sso_arrivals}}
			WHERE [[domain]] = {:domain} AND [[workspace_id]] != {:target} AND [[workspace_id]] IN (
				SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[organization]] = {:organization})`).Bind(dbx.Params{
			"domain": domain, "target": target, "organization": reader.OrganizationID,
		}).Execute(); err != nil {
			return err
		}
		if target == "" {
			return nil
		}
		_, err = txApp.DB().NewQuery(`INSERT INTO {{leafen_workspace_sso_arrivals}} ([[workspace_id]], [[domain]], [[created_at]])
			VALUES ({:target}, {:domain}, {:now}) ON CONFLICT DO NOTHING`).Bind(dbx.Params{
			"target": target, "domain": domain, "now": time.Now().UTC().UnixMilli(),
		}).Execute()
		return err
	})
	switch {
	case errors.Is(err, errSSOArrivalDomainNotFound):
		return apiError(event, http.StatusNotFound, errorCodeSSOArrivalNotFound, "The server's verified domains have no such domain.")
	case errors.Is(err, errSSOArrivalInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeSSOArrivalInvalid, "workspaceId must be one of the organization's workspaces.")
	case errors.Is(err, errSSOArrivalNotHeld):
		return apiError(event, http.StatusForbidden, errorCodeSSOArrivalNotHeld,
			"Only the server's administrators and the administrators of the SSO connection holding this domain name where its newcomers land; "+
				"GET "+workspaceServerSignInPath+" marks the domains you may name (canNameArrival). Workspace members still join by invitation.")
	case err != nil:
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceNotFound,
			"Couldn't change where newcomers land.", "server_sign_in", "arrival", errorCodeWorkspaceNotFound, err)
	}
	response, err := loadServerSignInState(event.App, reader)
	if err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceNotFound,
			"Couldn't read the server's login settings.", "server_sign_in", "reread", errorCodeWorkspaceNotFound, err)
	}
	return event.JSON(http.StatusOK, response)
}

var errSSOArrivalDomainNotFound = errors.New(errorCodeSSOArrivalNotFound)
