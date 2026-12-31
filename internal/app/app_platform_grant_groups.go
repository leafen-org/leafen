package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app may be granted to an organization's groups, made in its settings or
// the company groups its members are on (sso_connections.go): the grant
// names the group,
// never its people, so whoever is in the group now may use the app, and one
// SCIM takes out of the group may not. The hourly pass over app workspaces
// takes people out of them as for any other grant change.

const (
	appGrantGroupPrefix = "group:"
	// An app asks after this many groups in one read of its people.
	appGrantsMaxGroups = 100
	appGroupsWindow    = 500
)

var errAppGroupCursorInvalid = errors.New("app group cursor invalid")

// appPersonGroupSubjects are the grant subjects of the groups of an
// organization the person is in now.
func appPersonGroupSubjects(app core.App, tenancyKey, userID string) ([]string, error) {
	return appGroupSubjectsAs(app, tenancyKey, userID, organizationMemberStatusActive)
}

// appGroupSubjectsAs are those of the groups that hold them in a standing in
// the organization: active, or deactivated, whose groups keep them for when
// they are back.
func appGroupSubjectsAs(app core.App, tenancyKey, userID, status string) ([]string, error) {
	organizationID := appTenancyOrganization(tenancyKey)
	if organizationID == "" || userID == "" {
		return nil, nil
	}
	subjects := []string{}
	err := app.DB().NewQuery(`
		SELECT {:prefix} || [[link]].[[group_id]] FROM {{leafen_organization_group_members}} [[link]]
		JOIN {{leafen_organization_groups}} [[group]] ON [[group]].[[id]] = [[link]].[[group_id]]
		JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[id]] = [[link]].[[organization_member_id]]
		WHERE [[group]].[[organization_id]] = {:organizationId} AND [[membership]].[[user]] = {:userId} AND [[membership]].[[status]] = {:status}
		UNION
		SELECT {:prefix} || [[link]].[[group_id]] FROM {{leafen_company_group_members}} [[link]]
		JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[link]].[[group_id]]
			AND [[group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL("[[link]]", "[[group]]") + `
		JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[organization]] = {:organizationId}
			AND [[membership]].[[user]] = [[link]].[[user_id]]
		WHERE [[link]].[[user_id]] = {:userId} AND [[membership]].[[status]] = {:status}
	`).Bind(dbx.Params{"prefix": appGrantGroupPrefix, "organizationId": organizationID, "userId": userID,
		"status": status}).Column(&subjects)
	return subjects, err
}

// appGrantGroupWindow is a window of an organization's groups an app may be
// granted to, by name from the cursor (the last one's normalized name and
// id) on, with how many people each has now and whether readerID, who
// chooses among them, is one ("" for no one); next goes on, "" at the end.
func appGrantGroupWindow(app core.App, tenancyKey, readerID, cursor string) ([]appGroupWire, string, error) {
	groups, next, err := organizationGroupWindow(app, appTenancyOrganization(tenancyKey), cursor, appGroupsWindow)
	if err != nil {
		return nil, "", err
	}
	mine, err := appPersonGroupSubjects(app, tenancyKey, readerID)
	for index := range groups {
		groups[index].Mine = slices.Contains(mine, appGrantGroupPrefix+groups[index].ID)
	}
	return groups, next, err
}

// organizationGroupWindow is a window, at most size long, of an
// organization's groups, made in its settings or the company's its active
// members are on, each with how many of its people are in it; none without
// an organization.
func organizationGroupWindow(app core.App, organizationID, cursor string, size int) ([]appGroupWire, string, error) {
	groups := []appGroupWire{}
	if organizationID == "" {
		return groups, "", nil
	}
	afterName, afterID := "", ""
	if cursor = strings.TrimSpace(cursor); cursor != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(cursor)
		name, id, found := strings.Cut(string(decoded), "\x00")
		if err != nil || !found || id == "" {
			return nil, "", errAppGroupCursorInvalid
		}
		afterName, afterID = name, id
	}
	rows := []struct {
		appGroupWire
		Key string `db:"sort_name"`
	}{}
	err := app.DB().NewQuery(`
		SELECT * FROM (
			SELECT [[group]].[[id]], [[group]].[[name]], 'manual' AS [[managed_by]], [[group]].[[normalized_name]] AS [[sort_name]],
				(SELECT COUNT(*) FROM {{leafen_organization_group_members}} [[link]] WHERE [[link]].[[group_id]] = [[group]].[[id]]) AS [[members]]
			FROM {{leafen_organization_groups}} [[group]]
			WHERE [[group]].[[organization_id]] = {:organizationId}
				AND ([[group]].[[normalized_name]], [[group]].[[id]]) > ({:afterName}, {:afterID})
			ORDER BY [[group]].[[normalized_name]], [[group]].[[id]] LIMIT {:limit}
		)
		UNION ALL
		SELECT * FROM (
			SELECT [[group]].[[id]], ` + companyGroupCalledInOrganizationSQL("[[group]]", "{:organizationId}") + `, 'scim', [[group]].[[normalized_name]],
				(SELECT COUNT(*) FROM {{leafen_company_group_members}} [[link]]
					JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[user]] = [[link]].[[user_id]]
						AND [[membership]].[[organization]] = {:organizationId} AND [[membership]].[[status]] = 'active'
					WHERE [[link]].[[group_id]] = [[group]].[[id]] AND ` + companyGroupMemberNowSQL("[[link]]", "[[group]]") + `)
			FROM {{leafen_company_groups}} [[group]]
			WHERE [[group]].[[deleted_at]] = 0 AND ` + organizationCompanyGroupSQL("[[group]].[[id]]", "{:organizationId}") + `
				AND ([[group]].[[normalized_name]], [[group]].[[id]]) > ({:afterName}, {:afterID})
			ORDER BY [[group]].[[normalized_name]], [[group]].[[id]] LIMIT {:limit}
		)
		ORDER BY [[sort_name]], [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"organizationId": organizationID, "afterName": afterName, "afterID": afterID,
		"limit": size + 1}).All(&rows)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > size {
		rows = rows[:size]
		last := rows[len(rows)-1]
		next = base64.RawURLEncoding.EncodeToString([]byte(last.Key + "\x00" + last.ID))
	}
	for _, row := range rows {
		groups = append(groups, row.appGroupWire)
	}
	return groups, next, nil
}

// validAppGrantGroups holds a grant's groups to its organization's, each
// found by its id.
func validAppGrantGroups(app core.App, tenancyKey string, groupIDs []string) (bool, error) {
	if len(groupIDs) == 0 {
		return true, nil
	}
	return organizationHasGroups(app, appTenancyOrganization(tenancyKey), groupIDs)
}

// appGroupsThere are those of the groups named that there are still, an
// organization's own or a company's.
func appGroupsThere(app core.App, groupIDs []string) (map[string]bool, error) {
	there := map[string]bool{}
	if len(groupIDs) == 0 {
		return there, nil
	}
	named, err := json.Marshal(groupIDs)
	if err != nil {
		return nil, err
	}
	found := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_organization_groups}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		UNION SELECT [[id]] FROM {{leafen_company_groups}} WHERE [[deleted_at]] = 0 AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(named)}).Column(&found); err != nil {
		return nil, err
	}
	for _, id := range found {
		there[id] = true
	}
	return there, nil
}

// organizationHasGroups is whether every group named is one of the
// organization's (organizationGroupWindow).
func organizationHasGroups(app core.App, organizationID string, groupIDs []string) (bool, error) {
	if organizationID == "" {
		return len(groupIDs) == 0, nil
	}
	for _, id := range groupIDs {
		var known bool
		if err := app.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_organization_groups}} WHERE [[id]] = {:id} AND [[organization_id]] = {:organizationId})
				OR EXISTS (SELECT 1 FROM {{leafen_company_groups}} [[group]]
					WHERE [[group]].[[id]] = {:id} AND [[group]].[[deleted_at]] = 0
						AND ` + organizationCompanyGroupSQL("[[group]].[[id]]", "{:organizationId}") + `)
		`).Bind(dbx.Params{"id": strings.TrimSpace(id), "organizationId": organizationID}).Row(&known); err != nil {
			return false, err
		}
		if !known {
			return false, nil
		}
	}
	return true, nil
}

// appGrantSubjects are who a person of a standing in the organization counts
// as in a grant: everyone, themself and their groups.
func appGrantSubjects(app core.App, tenancyKey, userID, status string) (string, error) {
	groups, err := appGroupSubjectsAs(app, tenancyKey, userID, status)
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(append([]string{"*", userID}, groups...))
	return string(encoded), err
}
