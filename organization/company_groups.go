package organization

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The company's groups (leafen_company_groups): lists of people under an
// SSO connection, not permissions. Its directory sends some over SCIM and
// keeps them; its administrators make others here and keep their lists, of
// the connection's people. Every service of the server uses them its own
// way — the documents as an organization's groups, of its members on the
// list (internal/app/sso_connections.go).

const companyGroupMembersShown = 500

var (
	errCompanyGroupNotFound       = errors.New(leafen.ErrorCodeCompanyGroupNotFound)
	errCompanyGroupNameInvalid    = errors.New(leafen.ErrorCodeCompanyGroupNameInvalid)
	errCompanyGroupNameTaken      = errors.New(leafen.ErrorCodeCompanyGroupNameTaken)
	errCompanyGroupDirectoryOwned = errors.New(leafen.ErrorCodeCompanyGroupDirectoryOwned)
)

func registerCompanyGroupRoutes(event *core.ServeEvent) {
	event.Router.GET(leafen.APIRoot+"/admin/sso/company-groups", listCompanyGroupsRoute)
	event.Router.POST(leafen.APIRoot+"/admin/sso/connections/{connectionId}/company-groups", createCompanyGroupRoute)
	event.Router.PATCH(leafen.APIRoot+"/admin/sso/company-groups/{groupId}", renameCompanyGroupRoute)
	event.Router.DELETE(leafen.APIRoot+"/admin/sso/company-groups/{groupId}", deleteCompanyGroupRoute)
	event.Router.PUT(leafen.APIRoot+"/admin/sso/company-groups/{groupId}/members", setCompanyGroupMembersRoute)
}

// companyGroupNameTaken says whether another group of the connection
// already has the name, as written: one told apart by case is another name.
func companyGroupNameTaken(app core.App, connectionID, name, exceptID string) (bool, error) {
	var taken bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_company_groups}}
		WHERE [[connection_id]] = {:connectionId} AND [[display_name]] = {:name} AND [[deleted_at]] = 0 AND [[id]] != {:exceptId})`).
		Bind(dbx.Params{"connectionId": connectionID, "name": name, "exceptId": exceptID}).Row(&taken)
	return taken, err
}

// refuseTakenCompanyGroupName refuses a name another group has.
func refuseTakenCompanyGroupName(app core.App, connectionID, name, exceptID string) error {
	taken, err := companyGroupNameTaken(app, connectionID, name, exceptID)
	if err == nil && taken {
		return errCompanyGroupNameTaken
	}
	return err
}

type storedCompanyGroup struct {
	ID               string `db:"id"`
	ConnectionID     string `db:"connection_id"`
	Source           string `db:"source"`
	DisplayName      string `db:"display_name"`
	ExternalID       string `db:"external_id"`
	ActiveGeneration int    `db:"active_generation"`
	MemberCount      int    `db:"member_count"`
}

const storedCompanyGroupColumns = `[[group]].[[id]], [[group]].[[connection_id]], [[group]].[[source]], [[group]].[[display_name]],
	[[group]].[[external_id]], [[group]].[[active_generation]],
	(SELECT COUNT(*) FROM {{leafen_company_group_members}} [[member]]
		WHERE [[member]].[[group_id]] = [[group]].[[id]] AND [[member]].[[generation]] = [[group]].[[active_generation]]) AS [[member_count]]`

func (group storedCompanyGroup) response() leafen.CompanyGroupResponse {
	return leafen.CompanyGroupResponse{
		ID: group.ID, ConnectionID: group.ConnectionID, Source: group.Source, Name: group.DisplayName,
		ExternalID: group.ExternalID, MemberCount: group.MemberCount,
	}
}

// heldCompanyGroup is a group of a connection the call's authority holds.
func heldCompanyGroup(event *core.RequestEvent, app core.App, groupID string) (storedCompanyGroup, ssoConnectionAccess, error) {
	authority, ok := leafen.SSOAuthorityOfRequest(event)
	if !ok {
		return storedCompanyGroup{}, ssoConnectionAccess{}, errAnswered
	}
	group := storedCompanyGroup{}
	err := app.DB().NewQuery(`SELECT ` + storedCompanyGroupColumns + ` FROM {{leafen_company_groups}} [[group]]
		WHERE [[group]].[[id]] = {:id} AND [[group]].[[deleted_at]] = 0`).Bind(dbx.Params{"id": groupID}).One(&group)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !authority.Holds(group.ConnectionID)) {
		return storedCompanyGroup{}, ssoConnectionAccess{}, errCompanyGroupNotFound
	}
	if err != nil {
		return storedCompanyGroup{}, ssoConnectionAccess{}, err
	}
	access, err := ssoAccessTo(app, authority, group.ConnectionID)
	return group, access, err
}

// errAnswered is a refusal already answered.
var errAnswered = errors.New("answered")

func companyGroupError(event *core.RequestEvent, err error, stage string) error {
	if errors.Is(err, errAnswered) {
		return nil
	}
	return ssoAPIError(event, err, stage)
}

// listCompanyGroupsRoute lists the groups of the connections the person
// administers, or of one (?connection=); ?groupId= reads one group with
// its people.
func listCompanyGroupsRoute(event *core.RequestEvent) error {
	authority, ok := leafen.SSOAuthorityOfRequest(event)
	if !ok {
		return nil
	}
	query := event.Request.URL.Query()
	if groupID := strings.TrimSpace(query.Get("groupId")); groupID != "" {
		group, _, err := heldCompanyGroup(event, event.App, groupID)
		if err != nil {
			return companyGroupError(event, err, "group-read")
		}
		response := group.response()
		response.Members = []leafen.SSOConnectionAdministratorResponse{}
		if err := event.App.DB().NewQuery(`SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]], [[user]].[[email]]
			FROM {{leafen_company_group_members}} [[member]] JOIN {{users}} [[user]] ON [[user]].[[id]] = [[member]].[[user_id]]
			WHERE [[member]].[[group_id]] = {:id} AND [[member]].[[generation]] = {:generation}
			ORDER BY lower([[user]].[[name]]), [[user]].[[id]] LIMIT {:limit}`).Bind(dbx.Params{
			"id": group.ID, "generation": group.ActiveGeneration, "limit": companyGroupMembersShown,
		}).All(&response.Members); err != nil {
			return ssoAPIError(event, err, "group-members")
		}
		return event.JSON(http.StatusOK, response)
	}
	scope := dbx.Params{"ssoScope": authority.ScopeJSON(), "connectionId": strings.TrimSpace(query.Get("connection"))}
	rows := []storedCompanyGroup{}
	if err := event.App.DB().NewQuery(`SELECT ` + storedCompanyGroupColumns + ` FROM {{leafen_company_groups}} [[group]]
		WHERE [[group]].[[deleted_at]] = 0 AND ` + leafen.SSOScopeSQL("[[group]].[[connection_id]]") + `
			AND ({:connectionId} = '' OR [[group]].[[connection_id]] = {:connectionId})
		ORDER BY lower([[group]].[[display_name]]), [[group]].[[id]]`).Bind(scope).All(&rows); err != nil {
		return ssoAPIError(event, err, "groups-read")
	}
	response := leafen.CompanyGroupListResponse{Groups: make([]leafen.CompanyGroupResponse, 0, len(rows))}
	for _, row := range rows {
		response.Groups = append(response.Groups, row.response())
	}
	return event.JSON(http.StatusOK, response)
}

func companyGroupName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", errCompanyGroupNameInvalid
	}
	return name, nil
}

func createCompanyGroupRoute(event *core.RequestEvent) error {
	access, ok := authorizeSSOConnection(event)
	if !ok {
		return nil
	}
	input := leafen.CompanyGroupInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, errCompanyGroupNameInvalid, "group-bind")
	}
	name, err := companyGroupName(input.Name)
	if err != nil {
		return ssoAPIError(event, err, "group-name")
	}
	id := core.GenerateDefaultRandomId()
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if err := refuseTakenCompanyGroupName(txApp, access.ConnectionID, name, ""); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		_, err := txApp.DB().Insert(leafen.CompanyGroupsTable, dbx.Params{
			"id": id, "connection_id": access.ConnectionID, "source": leafen.CompanyGroupSourceAdmin,
			"display_name": name, "normalized_name": normalizeSCIMGroupName(name), "external_id": "",
			"active_generation": 1, "current_payload_hash": "", "deleted_at": 0, "created_by": access.PrincipalID,
			"created_at": now, "updated_at": now,
		}).Execute()
		return err
	})
	if err != nil {
		return ssoAPIError(event, err, "group-create")
	}
	return event.JSON(http.StatusCreated, leafen.CompanyGroupResponse{
		ID: id, ConnectionID: access.ConnectionID, Source: leafen.CompanyGroupSourceAdmin, Name: name,
	})
}

// administeredGroup is a group its administrators keep, of a connection
// the call holds; one the directory keeps is changed in the identity
// provider.
func administeredGroup(event *core.RequestEvent) (storedCompanyGroup, ssoConnectionAccess, error) {
	group, access, err := heldCompanyGroup(event, event.App, strings.TrimSpace(event.Request.PathValue("groupId")))
	if err == nil && group.Source != leafen.CompanyGroupSourceAdmin {
		err = errCompanyGroupDirectoryOwned
	}
	return group, access, err
}

func renameCompanyGroupRoute(event *core.RequestEvent) error {
	group, access, err := administeredGroup(event)
	if err != nil {
		return companyGroupError(event, err, "group-rename-read")
	}
	input := leafen.CompanyGroupInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, errCompanyGroupNameInvalid, "group-rename-bind")
	}
	name, err := companyGroupName(input.Name)
	if err != nil {
		return ssoAPIError(event, err, "group-rename-name")
	}
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if err := refuseTakenCompanyGroupName(txApp, access.ConnectionID, name, group.ID); err != nil {
			return err
		}
		_, err := txApp.DB().NewQuery(`UPDATE {{leafen_company_groups}} SET [[display_name]] = {:name},
			[[normalized_name]] = {:normalized}, [[updated_at]] = {:now} WHERE [[id]] = {:id}`).Bind(dbx.Params{
			"name": name, "normalized": normalizeSCIMGroupName(name), "now": time.Now().UTC().UnixMilli(), "id": group.ID,
		}).Execute()
		return err
	})
	if err != nil {
		return ssoAPIError(event, err, "group-rename")
	}
	group.DisplayName = name
	return event.JSON(http.StatusOK, group.response())
}

func deleteCompanyGroupRoute(event *core.RequestEvent) error {
	group, _, err := administeredGroup(event)
	if err != nil {
		return companyGroupError(event, err, "group-delete-read")
	}
	if _, err := event.App.DB().Delete(leafen.CompanyGroupsTable, dbx.HashExp{"id": group.ID}).Execute(); err != nil {
		return ssoAPIError(event, err, "group-delete")
	}
	return event.NoContent(http.StatusNoContent)
}

// setCompanyGroupMembersRoute makes the people named by email the group's
// list, each one of the connection's people: on its verified domains, or
// sent by its directory.
func setCompanyGroupMembersRoute(event *core.RequestEvent) error {
	group, access, err := administeredGroup(event)
	if err != nil {
		return companyGroupError(event, err, "group-members-read")
	}
	input := leafen.CompanyGroupMembersInput{}
	if err := event.BindBody(&input); err != nil || len(input.Emails) > companyGroupMembersShown {
		return ssoAPIError(event, errSSOAdministratorInvalid, "group-members-bind")
	}
	err = event.App.RunInTransaction(func(txApp core.App) error {
		ids := map[string]bool{}
		listed := []string{}
		if err := txApp.DB().NewQuery(`SELECT DISTINCT [[user_id]] FROM {{leafen_company_group_members}} WHERE [[group_id]] = {:id}`).
			Bind(dbx.Params{"id": group.ID}).Column(&listed); err != nil {
			return err
		}
		for _, raw := range input.Emails {
			email, ok := leafen.NormalizeEmailIdentity(raw)
			if !ok {
				return errSSOAdministratorInvalid
			}
			account, err := leafen.FindAccountByEmail(txApp, email)
			if errors.Is(err, sql.ErrNoRows) {
				return errSSOAdministratorInvalid
			}
			if err != nil {
				return err
			}
			var connected int
			if err := txApp.DB().NewQuery(`SELECT EXISTS (` + connectionManagedDomainSQL("{:connectionId}", "{:userId}") + `)
				OR EXISTS (SELECT 1 FROM {{leafen_sso_people}} WHERE [[connection_id]] = {:connectionId} AND [[user_id]] = {:userId})`).
				Bind(dbx.Params{"connectionId": access.ConnectionID, "userId": account.Id}).Row(&connected); err != nil {
				return err
			}
			if connected == 0 {
				return errSSOAdministratorInvalid
			}
			ids[account.Id] = true
		}
		if _, err := txApp.DB().Delete(leafen.CompanyGroupMembersTable, dbx.HashExp{"group_id": group.ID}).Execute(); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		for id := range ids {
			if _, err := txApp.DB().Insert(leafen.CompanyGroupMembersTable, dbx.Params{
				"group_id": group.ID, "generation": group.ActiveGeneration, "user_id": id, "created_at": now,
			}).Execute(); err != nil {
				return err
			}
		}
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_company_groups}} SET [[updated_at]] = {:now} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"now": now, "id": group.ID}).Execute(); err != nil {
			return err
		}
		// The organizations of the people who were or are on it follow who
		// is in it now, and so do the apps given to it.
		for id := range ids {
			listed = append(listed, id)
		}
		if err := leafen.CompanyPeopleChanged(txApp, listed, now); err != nil {
			return err
		}
		group.MemberCount = len(ids)
		return nil
	})
	if err != nil {
		return ssoAPIError(event, err, "group-members")
	}
	return event.JSON(http.StatusOK, group.response())
}
