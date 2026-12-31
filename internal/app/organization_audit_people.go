package app

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The audit log is narrowed to one person's lines most of all once they
// left, and the filter offered the organization's members and whoever the
// lines on the screen were by: someone removed a hundred lines ago was
// nowhere in it, nor was an app (2026-12-28). These are the people and apps
// the log has lines by that the organization's member list doesn't have:
// who left it, and the accounts its apps act as; of a workspace's own
// lines, whose reader has no member list, everyone they are by. Whoever
// deleted their account is no one by name (organization_audit_gone_people.go):
// their lines are found together.

// organizationAuditDeletedActors is the log's actor for everyone who has
// deleted their account; no account's ID is as short.
const organizationAuditDeletedActors = "deleted"

// organizationAuditDeletedActorSQL is whether a line is by an account that
// is no more, and not by what was never a person.
func organizationAuditDeletedActorSQL() string {
	return `[[actor_id]] NOT IN ('', 'scim', '` + leafenSystemAuthorID + `') AND NOT EXISTS (SELECT 1 FROM {{users}} [[person]]
		WHERE [[person]].[[id]] = {{leafen_organization_audit_events}}.[[actor_id]] AND ` + accountKeptSQL("person") + `)`
}

func listOrganizationAuditPeopleRoute(event *core.RequestEvent) error {
	scope, ok := authorizeOrganizationAuditRead(event)
	if !ok {
		return nil
	}
	query := strings.TrimSpace(event.Request.URL.Query().Get("q"))
	if utf8.RuneCountInString(query) > organizationAuditMaxFilterRunes {
		return organizationAuditError(event, refuse(errOrganizationAuditInvalid, "q is at most %d characters", organizationAuditMaxFilterRunes), "people-query")
	}
	flushReadLog(event.App)
	response, err := listOrganizationAuditPeople(event.App, scope, query)
	if err != nil {
		return organizationAuditError(event, err, "people-list")
	}
	return event.JSON(http.StatusOK, response)
}

func listOrganizationAuditPeople(app core.App, scope organizationAuditScope, query string) (organizationAuditPeopleResponse, error) {
	params := dbx.Params{"organizationId": scope.OrganizationID}
	conditions := append([]string{"[[organization_id]] = {:organizationId}"},
		organizationAuditScopeConditions(organizationAuditFilter{Workspace: scope.WorkspaceID, WorkspaceOwner: scope.WorkspaceOwner}, params)...)
	rows := []struct {
		UserID  string `db:"user_id"`
		Name    string `db:"name"`
		Kept    bool   `db:"kept"`
		App     bool   `db:"app"`
		Current bool   `db:"current"`
	}{}
	if err := queryAll(app.DB().NewQuery(`SELECT [[actor]].[[actor_id]] AS [[user_id]], COALESCE(`+accountNameOrEmailSQL("person")+`, '') AS [[name]],
			COALESCE(`+accountKeptSQL("person")+`, 0) AS [[kept]], `+integrationAccountSQL("[[actor]].[[actor_id]]")+` AS [[app]],
			EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[membership]]
				WHERE [[membership]].[[organization]] = {:organizationId} AND [[membership]].[[user]] = [[actor]].[[actor_id]]) AS [[current]]
		FROM (SELECT DISTINCT [[actor_id]] FROM {{leafen_organization_audit_events}}
			WHERE `+strings.Join(conditions, " AND ")+` AND [[actor_id]] NOT IN ('', 'scim', '`+leafenSystemAuthorID+`')) [[actor]]
		LEFT JOIN {{users}} [[person]] ON [[person]].[[id]] = [[actor]].[[actor_id]]`).Bind(params), &rows); err != nil {
		return organizationAuditPeopleResponse{}, err
	}
	response := organizationAuditPeopleResponse{People: []organizationAuditPerson{}}
	words := strings.ToLower(query)
	for _, row := range rows {
		person := organizationAuditPerson{UserID: row.UserID, Name: row.Name, Standing: organizationAuditStandingLeft}
		switch {
		case !row.Kept:
			response.Deleted = true
			continue
		case row.App:
			person.Standing = organizationAuditStandingApp
		case row.Current && scope.WorkspaceID == "":
			// The member list has them.
			continue
		case row.Current:
			person.Standing = organizationAuditStandingMember
		}
		if person.Name != "" && strings.Contains(strings.ToLower(person.Name), words) {
			response.People = append(response.People, person)
		}
	}
	slices.SortFunc(response.People, func(left, right organizationAuditPerson) int {
		if order := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); order != 0 {
			return order
		}
		return strings.Compare(left.UserID, right.UserID)
	})
	if len(response.People) > organizationAuditPeopleMost {
		response.People, response.More = response.People[:organizationAuditPeopleMost], true
	}
	return response, nil
}
