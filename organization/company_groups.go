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

// The company's groups (leafen_company_groups): lists of people, not
// permissions. Under an SSO connection its directory sends some over SCIM and
// keeps them, or where it doesn't, its sign-ins' groups claim fills some
// (internal/app/sso_groups_claim.go); its administrators make others here and
// keep their lists, of the connection's people. The server's administrators
// make the server's own beside them, of any account on the server
// (internal/app/server_company_groups.go): a server has groups with no
// connection too, and their routes take its ID, "server", where a
// connection's goes. Who came on each and who went is kept with what did it. Every service of the server uses them its own
// way — the documents as an organization's groups, of its members on the
// list (internal/app/sso_connections.go).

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
	event.Router.GET(leafen.APIRoot+"/admin/sso/company-groups/{groupId}/candidates", listCompanyGroupCandidatesRoute)
	event.Router.GET(leafen.APIRoot+"/admin/sso/company-groups/{groupId}/changes", listCompanyGroupChangesRoute)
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
	SyncedAt         int64  `db:"synced_at"`
	MemberCount      int    `db:"member_count"`
}

var storedCompanyGroupColumns = `[[group]].[[id]], [[group]].[[connection_id]], [[group]].[[source]], [[group]].[[display_name]],
	[[group]].[[external_id]], [[group]].[[active_generation]], [[group]].[[synced_at]],
	(SELECT COUNT(*) FROM {{leafen_company_group_members}} [[member]]
		WHERE [[member]].[[group_id]] = [[group]].[[id]] AND ` + leafen.CompanyGroupMemberNowSQL("[[member]]", "[[group]]") + `) AS [[member_count]]`

func (group storedCompanyGroup) response() leafen.CompanyGroupResponse {
	return leafen.CompanyGroupResponse{
		ID: group.ID, ConnectionID: group.ConnectionID, Source: group.Source, Name: group.DisplayName,
		ExternalID: group.ExternalID, SyncedAt: group.SyncedAt, MemberCount: group.MemberCount,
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
	access, err := companyGroupsAccess(app, authority, group.ConnectionID)
	return group, access, err
}

// companyGroupsAccess is an authority's access to the groups under a
// connection, or to the server's own, which the server's administrators alone
// hold: to anyone else they are a connection that isn't there.
func companyGroupsAccess(app core.App, authority leafen.SSOAuthority, connectionID string) (ssoConnectionAccess, error) {
	if connectionID != leafen.ServerCompanyGroupsID {
		return ssoAccessTo(app, authority, connectionID)
	}
	if !authority.Administrator {
		return ssoConnectionAccess{}, leafen.ErrSSOConnectionNotHeld
	}
	return ssoConnectionAccess{ConnectionID: connectionID, PrincipalID: authority.PrincipalID, Administrator: true}, nil
}

// companyGroupMembersOf is whose accounts a group under the connection can
// hold, as connectionEmailAccounts takes it — "" for every account, whom the
// server's own hold — and the rule its lines go by.
func companyGroupMembersOf(connectionID string) (people, rule string) {
	if connectionID == leafen.ServerCompanyGroupsID {
		return "", serverGroupMembersRule
	}
	return connectionID, companyGroupMembersRule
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
// administers and, for the server's administrators, the server's own, or
// those of one (?connection=); ?groupId= reads one group with
// a window of its people, and ?cursor= the next window
// (company_group_members.go).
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
		err = companyGroupMembersWindow(event.Request.Context(), event.App, group, query.Get("cursor"), &response)
		if errors.Is(err, errManagedUsersCursor) {
			return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeInvalidInput,
				"Check cursor: give the nextCursor of the group's last read, or none to start.")
		}
		if err != nil {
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

// companyGroupNameTakes is what a group's name takes, as a request without
// one is told.
const companyGroupNameTakes = "the group's name, 1 to 100 characters."

func companyGroupName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", errCompanyGroupNameInvalid
	}
	return name, nil
}

func createCompanyGroupRoute(event *core.RequestEvent) error {
	authority, ok := leafen.SSOAuthorityOfRequest(event)
	if !ok {
		return nil
	}
	access, err := companyGroupsAccess(event.App, authority, strings.TrimSpace(event.Request.PathValue("connectionId")))
	if err != nil {
		return ssoAPIError(event, err, "group-create-authorize")
	}
	input := leafen.CompanyGroupInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, errCompanyGroupNameInvalid, "group-bind")
	}
	// A request without what it needs is told which (internal/app/api_missing_input.go).
	if strings.TrimSpace(input.Name) == "" {
		return leafen.RefuseMissingInput(event, leafen.ErrorCodeCompanyGroupNameInvalid, "name", companyGroupNameTakes)
	}
	name, err := companyGroupName(input.Name)
	if err != nil {
		return ssoAPIError(event, err, "group-name")
	}
	id := core.GenerateDefaultRandomId()
	now := time.Now().UTC().UnixMilli()
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if access.ConnectionID == leafen.ServerCompanyGroupsID {
			if err := leafen.KeepServerCompanyGroups(txApp, access.PrincipalID); err != nil {
				return err
			}
		}
		if err := refuseTakenCompanyGroupName(txApp, access.ConnectionID, name, ""); err != nil {
			return err
		}
		if _, err := txApp.DB().Insert(leafen.CompanyGroupsTable, dbx.Params{
			"id": id, "connection_id": access.ConnectionID, "source": leafen.CompanyGroupSourceAdmin,
			"display_name": name, "normalized_name": normalizeSCIMGroupName(name), "external_id": "",
			"active_generation": 1, "current_payload_hash": "", "deleted_at": 0, "created_by": access.PrincipalID,
			"created_at": now, "updated_at": now, "synced_at": now,
		}).Execute(); err != nil {
			return err
		}
		return recordAdministeredGroup(txApp, access, storedCompanyGroup{ID: id, ConnectionID: access.ConnectionID, DisplayName: name},
			leafen.CompanyGroupMade, now)
	})
	if err != nil {
		return ssoAPIError(event, err, "group-create")
	}
	return event.JSON(http.StatusCreated, leafen.CompanyGroupResponse{
		ID: id, ConnectionID: access.ConnectionID, Source: leafen.CompanyGroupSourceAdmin, Name: name, SyncedAt: now,
	})
}

// administeredGroup is a group its administrators keep, of a connection
// the call holds: one they made, or with claimed, one the sign-ins' claim
// fills, which they may call something people read — the claim finds it by
// the value it names it by — and take away. One the directory keeps, and the
// people of either, are changed in the identity provider.
func administeredGroup(event *core.RequestEvent, claimed bool) (storedCompanyGroup, ssoConnectionAccess, error) {
	group, access, err := heldCompanyGroup(event, event.App, strings.TrimSpace(event.Request.PathValue("groupId")))
	if err == nil && group.Source != leafen.CompanyGroupSourceAdmin && !(claimed && group.Source == leafen.CompanyGroupSourceClaim) {
		err = errCompanyGroupDirectoryOwned
	}
	return group, access, err
}

// recordAdministeredGroup keeps what an administrator did to a group itself:
// made it, renamed it or took it away.
func recordAdministeredGroup(app core.App, access ssoConnectionAccess, group storedCompanyGroup, change string, now int64) error {
	if err := leafen.RecordCompanyGroupChange(app, leafen.CompanyGroupChange{GroupID: group.ID, ConnectionID: group.ConnectionID,
		Change: change, Source: leafen.CompanyGroupChangeByAdmin, ActorID: access.PrincipalID, Detail: group.DisplayName}, now); err != nil {
		return err
	}
	return leafen.RecordCompanyGroupAudit(app, access.PrincipalID, "company_group."+change, group.ConnectionID, group.ID, group.DisplayName, 0, 0)
}

// listCompanyGroupChangesRoute gives a window of what changed a group, newest
// first (internal/app/company_group_changes.go); ?cursor= goes on.
func listCompanyGroupChangesRoute(event *core.RequestEvent) error {
	group, _, err := heldCompanyGroup(event, event.App, strings.TrimSpace(event.Request.PathValue("groupId")))
	if err != nil {
		return companyGroupError(event, err, "group-changes-group")
	}
	changes, err := leafen.CompanyGroupChangesWindow(event.App, group.ID, event.Request.URL.Query().Get("cursor"))
	if errors.Is(err, leafen.ErrCompanyGroupChangesCursor) {
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeInvalidInput,
			"Check cursor: give the nextCursor of the group's last read, or none to start.")
	}
	if err != nil {
		return ssoAPIError(event, err, "group-changes")
	}
	return event.JSON(http.StatusOK, changes)
}

func renameCompanyGroupRoute(event *core.RequestEvent) error {
	group, access, err := administeredGroup(event, true)
	if err != nil {
		return companyGroupError(event, err, "group-rename-read")
	}
	input := leafen.CompanyGroupInput{}
	if err := event.BindBody(&input); err != nil {
		return ssoAPIError(event, errCompanyGroupNameInvalid, "group-rename-bind")
	}
	if strings.TrimSpace(input.Name) == "" {
		return leafen.RefuseMissingInput(event, leafen.ErrorCodeCompanyGroupNameInvalid, "name", companyGroupNameTakes)
	}
	name, err := companyGroupName(input.Name)
	if err != nil {
		return ssoAPIError(event, err, "group-rename-name")
	}
	err = event.App.RunInTransaction(func(txApp core.App) error {
		if err := refuseTakenCompanyGroupName(txApp, access.ConnectionID, name, group.ID); err != nil {
			return err
		}
		now := time.Now().UTC().UnixMilli()
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_company_groups}} SET [[display_name]] = {:name},
			[[normalized_name]] = {:normalized}, [[updated_at]] = {:now} WHERE [[id]] = {:id}`).Bind(dbx.Params{
			"name": name, "normalized": normalizeSCIMGroupName(name), "now": now, "id": group.ID,
		}).Execute(); err != nil {
			return err
		}
		if name == group.DisplayName {
			leafen.AdministratorRequestChangedNothing(event)
			return nil
		}
		renamed := group
		renamed.DisplayName = name
		return recordAdministeredGroup(txApp, access, renamed, leafen.CompanyGroupRenamed, now)
	})
	if err != nil {
		return ssoAPIError(event, err, "group-rename")
	}
	group.DisplayName = name
	return event.JSON(http.StatusOK, group.response())
}

func deleteCompanyGroupRoute(event *core.RequestEvent) error {
	group, access, err := administeredGroup(event, true)
	if err != nil {
		return companyGroupError(event, err, "group-delete-read")
	}
	remove := func(txApp core.App) error {
		now := time.Now().UTC().UnixMilli()
		people, err := companyGroupsPeople(txApp, "[[group]].[[id]]", group.ID)
		if err != nil {
			return err
		}
		if _, err := txApp.DB().Delete(leafen.CompanyGroupsTable, dbx.HashExp{"id": group.ID}).Execute(); err != nil {
			return err
		}
		if err := recordAdministeredGroup(txApp, access, group, leafen.CompanyGroupDeleted, now); err != nil {
			return err
		}
		return leafen.CompanyPeopleChanged(txApp, people, []string{group.ID}, now)
	}
	// What was given to the group goes with it and doesn't come back with
	// another of its name: a key's call asks its person
	// (internal/app/user_key_acting_ask.go).
	if err := leafen.RehearseBeforeAsking(event, remove); err != nil {
		return ssoAPIError(event, err, "group-delete")
	}
	if asked, err := leafen.AskBeforeActing(event); asked {
		return err
	}
	if err := event.App.RunInTransaction(remove); err != nil {
		return ssoAPIError(event, err, "group-delete")
	}
	return event.NoContent(http.StatusNoContent)
}

// companyGroupsPeople are the people on the groups the column names by value,
// read before the groups go: the organizations they are in hear that what the
// groups gave them went (leafen.CompanyPeopleChanged), their open screens and
// the apps given to the groups with them, rather than at their next read. A
// directory's group says so as its list is cleared, and a place that ran out
// or a login took away as it goes.
func companyGroupsPeople(app core.App, column, value string) ([]string, error) {
	people := []string{}
	err := app.DB().NewQuery(`SELECT DISTINCT [[member]].[[user_id]] FROM {{leafen_company_groups}} [[group]]
		JOIN {{leafen_company_group_members}} [[member]] ON [[member]].[[group_id]] = [[group]].[[id]]
			AND ` + leafen.CompanyGroupMemberNowSQL("[[member]]", "[[group]]") + `
		WHERE ` + column + ` = {:value} AND [[group]].[[deleted_at]] = 0`).Bind(dbx.Params{"value": value}).Column(&people)
	return people, err
}

// setCompanyGroupMembersRoute makes the group's list what the save asks —
// the people named by email or ID, or those it puts on and takes off, the rest
// staying as they are (emailListEdit) — each put on one of the connection's
// people: on its verified domains, or sent by its directory; on a group of
// the server's own, any account on the server. A list with lines that can't be on it is refused naming each (connectionEmailAccounts).
func setCompanyGroupMembersRoute(event *core.RequestEvent) error {
	group, access, err := administeredGroup(event, false)
	if err != nil {
		return companyGroupError(event, err, "group-members-read")
	}
	input := leafen.CompanyGroupMembersInput{}
	if err := event.BindBody(&input); err != nil {
		return leafen.APIError(event, http.StatusBadRequest, leafen.ErrorCodeCompanyGroupMembersInvalid,
			"Check emails: give the group's people as a list of their emails.")
	}
	// The whole list, [] for none — one left out takes no one off the group —
	// or the lines to change.
	if input.Emails == nil && input.Add == nil && input.Remove == nil {
		return leafen.RefuseMissingInput(event, leafen.ErrorCodeCompanyGroupMembersInvalid, "emails",
			emailListEditTakes("the group's people"))
	}
	if input.Emails != nil && (input.Add != nil || input.Remove != nil) {
		return refuseEmailListEditBoth(event, leafen.ErrorCodeCompanyGroupMembersInvalid)
	}
	people, rule := companyGroupMembersOf(access.ConnectionID)
	edit, err := readEmailListEdit(event.App, emailListEditInput{Emails: input.Emails, Add: input.Add, Remove: input.Remove},
		people, leafen.ErrorCodeCompanyGroupMembersInvalid, rule)
	change := companyGroupMembersChange{}
	if err == nil {
		if change, err = saveCompanyGroupMembers(event.App, access, group, edit); err == nil && len(change.Added)+len(change.Removed) == 0 {
			leafen.AdministratorRequestChangedNothing(event)
		}
	}
	if err == nil {
		// The group as saved: its people now, which another save may have
		// changed beside this one's lines.
		group, _, err = heldCompanyGroup(event, event.App, group.ID)
	}
	if err != nil {
		return companyGroupError(event, err, "group-members")
	}
	response := group.response()
	// The list is saved; who of them is a guest is said beside it.
	if response.AddedGuests, err = companyGroupGuestsAdded(event.Request.Context(), event.App, change.Added); err != nil {
		event.App.Logger().Warn("leafen: which of the people put on a company group are guests couldn't be read", "error", err)
	}
	return event.JSON(http.StatusOK, response)
}
