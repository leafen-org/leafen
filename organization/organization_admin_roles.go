package organization

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	leafen "leafen.org/leafen/internal/app"
)

// adminRoleStore keeps the admin roles an organization's owner gives
// members, each over one area of its settings, and those they give company
// groups, whose people hold them while they are on the group
// (internal/app/organization_admin_groups.go).
type adminRoleStore struct{}

// groupAdminRolesSQL selects the admin roles people hold as a company
// group's, as organization_id, user_id and role, of the rows the condition
// keeps: told of the group's row [[named]] and the person's [[seat]].
func groupAdminRolesSQL(condition string) string {
	return `SELECT [[named]].[[organization_id]], [[seat]].[[user_id]], [[named]].[[role]]
		FROM {{leafen_organization_admin_groups}} [[named]]
		JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[named]].[[group_id]] AND [[group]].[[deleted_at]] = 0
		JOIN {{leafen_company_group_members}} [[seat]] ON [[seat]].[[group_id]] = [[group]].[[id]]
			AND ` + leafen.CompanyGroupMemberNowSQL("[[seat]]", "[[group]]") + `
		WHERE ` + condition
}

// Assigned reads the person's admin roles in the organizations, by
// organization.
func (adminRoleStore) Assigned(app core.App, principalID string, organizationIDs []string) (map[string][]string, error) {
	roles := map[string][]string{}
	if len(organizationIDs) == 0 {
		return roles, nil
	}
	params := dbx.Params{"principalId": principalID}
	placeholders := make([]string, 0, len(organizationIDs))
	for index, organizationID := range organizationIDs {
		key := fmt.Sprintf("organization%d", index)
		params[key] = organizationID
		placeholders = append(placeholders, "{:"+key+"}")
	}
	rows := []struct {
		OrganizationID string `db:"organization_id"`
		Role           string `db:"role"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[organization_id]], [[role]] FROM {{leafen_organization_admin_roles}}
		WHERE [[user_id]] = {:principalId} AND [[organization_id]] IN (` + leafen.JoinSQL(placeholders) + `)
		UNION
		SELECT [[organization_id]], [[role]] FROM (` +
		groupAdminRolesSQL(`[[seat]].[[user_id]] = {:principalId} AND [[named]].[[organization_id]] IN (`+leafen.JoinSQL(placeholders)+`)`) + `)
		ORDER BY 1, 2
	`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		roles[row.OrganizationID] = append(roles[row.OrganizationID], row.Role)
	}
	return roles, nil
}

// Members reads the admin roles of an organization's members, by user: those
// given to them and those they hold by a company group.
func (adminRoleStore) Members(app core.App, organizationID string) (map[string]leafen.OrganizationMemberAdminRoles, error) {
	rows := []struct {
		UserID  string `db:"user_id"`
		Role    string `db:"role"`
		ByGroup bool   `db:"by_group"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[user_id]], [[role]], 0 AS [[by_group]] FROM {{leafen_organization_admin_roles}}
		WHERE [[organization_id]] = {:organizationId}
		UNION
		SELECT [[user_id]], [[role]], 1 FROM (` + groupAdminRolesSQL(`[[named]].[[organization_id]] = {:organizationId}`) + `)
		ORDER BY 1, 2
	`).Bind(dbx.Params{"organizationId": organizationID}).All(&rows); err != nil {
		return nil, err
	}
	roles := map[string]leafen.OrganizationMemberAdminRoles{}
	for _, row := range rows {
		held := roles[row.UserID]
		if row.ByGroup {
			held.ByGroup = append(held.ByGroup, row.Role)
		} else {
			held.Given = append(held.Given, row.Role)
		}
		roles[row.UserID] = held
	}
	return roles, nil
}

// Groups reads the company groups whose people hold admin roles in an
// organization, a row for each role, with how many of its active members
// each has.
func (adminRoleStore) Groups(app core.App, organizationID string) ([]leafen.OrganizationAdminGroup, error) {
	groups := []leafen.OrganizationAdminGroup{}
	err := app.DB().NewQuery(`
		SELECT [[named]].[[group_id]], ` + leafen.CompanyGroupCalledInOrgSQL("[[group]]", "{:organizationId}") + ` AS [[name]], [[named]].[[role]],
			(SELECT COUNT(*) FROM {{leafen_company_group_members}} [[seat]]
				JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[user]] = [[seat]].[[user_id]]
					AND [[membership]].[[organization]] = [[named]].[[organization_id]] AND [[membership]].[[status]] = {:active}
					AND [[membership]].[[role]] != {:guest}
				WHERE [[seat]].[[group_id]] = [[group]].[[id]] AND ` + leafen.CompanyGroupMemberNowSQL("[[seat]]", "[[group]]") + `) AS [[people]]
		FROM {{leafen_organization_admin_groups}} [[named]]
		JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[named]].[[group_id]] AND [[group]].[[deleted_at]] = 0
		WHERE [[named]].[[organization_id]] = {:organizationId}
		ORDER BY [[group]].[[normalized_name]], [[named]].[[group_id]], [[named]].[[role]]
	`).Bind(dbx.Params{"organizationId": organizationID, "active": leafen.OrganizationMemberStatusActive,
		"guest": leafen.OrganizationRoleGuest}).All(&groups)
	return groups, err
}

// SetGroup gives a company group's people an admin role, or takes it back.
func (adminRoleStore) SetGroup(app core.App, organizationID, groupID, role, assignedBy string, holds bool) error {
	statement := `DELETE FROM {{leafen_organization_admin_groups}}
		WHERE [[organization_id]] = {:organizationId} AND [[group_id]] = {:groupId} AND [[role]] = {:role}`
	if holds {
		statement = `INSERT OR IGNORE INTO {{leafen_organization_admin_groups}}
				([[organization_id]], [[group_id]], [[role]], [[assigned_by]], [[created_at]])
			VALUES ({:organizationId}, {:groupId}, {:role}, {:assignedBy}, {:now})`
	}
	params := dbx.Params{"organizationId": organizationID, "groupId": groupID, "role": role}
	if holds {
		params["assignedBy"], params["now"] = assignedBy, time.Now().UTC().UnixMilli()
	}
	_, err := app.DB().NewQuery(statement).Bind(params).Execute()
	return err
}

func (adminRoleStore) Add(app core.App, organizationID, userID, role, assignedBy string) error {
	_, err := app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_organization_admin_roles}}
			([[organization_id]], [[user_id]], [[role]], [[assigned_by]], [[created_at]])
		VALUES ({:organizationId}, {:userId}, {:role}, {:assignedBy}, {:now})
	`).Bind(dbx.Params{
		"organizationId": organizationID, "userId": userID, "role": role,
		"assignedBy": assignedBy, "now": time.Now().UTC().UnixMilli(),
	}).Execute()
	return err
}

func (adminRoleStore) Remove(app core.App, organizationID, userID, role string) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_organization_admin_roles}}
		WHERE [[organization_id]] = {:organizationId} AND [[user_id]] = {:userId} AND [[role]] = {:role}
	`).Bind(dbx.Params{"organizationId": organizationID, "userId": userID, "role": role}).Execute()
	return err
}
