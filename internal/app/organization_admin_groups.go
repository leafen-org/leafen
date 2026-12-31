package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's owner gives an admin role to a company group as to a
// member ("the people of this group are administrators"): whoever is on the
// group now and an active member of the organization holds it, and loses it
// the moment they leave the group, its directory deletes the group or its
// sign-in connection goes. It is counted as a person's roles are read
// (OrganizationAdminRoleStore.Assigned), never written to the person, so a
// role the owner gave someone themselves stays whatever groups they are in.
//
// Only the admin roles are given so, never the ownership: an organization has
// one owner, who passes it on themselves, so it always has someone who can
// take a role back from a group — however the group's people change, and
// with the group gone. And only a company group takes one, not a group made
// in the organization's settings: whoever manages people there says who is
// in those, and could have made themselves any administrator.
//
// No upgrade, import or directory names a group here: the owner alone does,
// and the audit log keeps it.

var errOrganizationAdminGroup = organizationSettingsRefused(
	"targetId is a company group with a member of this organization on it, as its settings list them (managedBy scim); a group made in the settings takes no admin role")

// organizationAdminGroupName is what the company calls a group named here,
// "" for one it has no more.
func organizationAdminGroupName(app core.App, organizationID, groupID string) (string, error) {
	name := ""
	err := app.DB().NewQuery(`SELECT ` + companyGroupCalledInOrganizationSQL("[[company]]", "{:organizationId}") + ` FROM {{leafen_company_groups}} [[company]]
		WHERE [[company]].[[id]] = {:id} AND [[company]].[[deleted_at]] = 0
			AND (` + organizationCompanyGroupSQL("[[company]].[[id]]", "{:organizationId}") + `
				OR EXISTS (SELECT 1 FROM {{` + organizationAdminGroupsTable + `}} [[named]]
					WHERE [[named]].[[organization_id]] = {:organizationId} AND [[named]].[[group_id]] = [[company]].[[id]]))`).
		Bind(dbx.Params{"id": strings.TrimSpace(groupID), "organizationId": organizationID}).Row(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// mutateOrganizationAdminGroup gives the people of a company group an admin
// role, or takes it back from them, and answers the groups that hold one.
func mutateOrganizationAdminGroup(
	app core.App, authorization organizationAuthorization, input organizationSettingsMutationInput,
) ([]organizationSettingsAdminGroup, error) {
	store, role := organizationPolicy.AdminRoles, strings.ToLower(strings.TrimSpace(input.Value))
	if store == nil || authorization.Role != organizationRoleOwner || !validOrganizationAdminRole(role) {
		return nil, organizationSettingsRefused("the owner gives a company group's people an admin role: value is one of %s",
			strings.Join(organizationAdminRoles, ", "))
	}
	groupID, holds := strings.TrimSpace(input.TargetID), input.Action == organizationSettingsActionAdminGroupAdd
	if holds {
		var here bool
		if err := app.DB().NewQuery(`SELECT ` + organizationCompanyGroupSQL("{:id}", "{:organizationId}")).
			Bind(dbx.Params{"id": groupID, "organizationId": authorization.OrganizationID}).Row(&here); err != nil {
			return nil, err
		}
		if !here {
			return nil, errOrganizationAdminGroup
		}
	}
	if err := store.SetGroup(app, authorization.OrganizationID, groupID, role, authorization.PrincipalID, holds); err != nil {
		return nil, err
	}
	return loadOrganizationSettingsAdminGroups(app, authorization.OrganizationID)
}

// loadOrganizationSettingsAdminGroups are the company groups that hold an
// admin role in the organization, a row for each role, by name.
func loadOrganizationSettingsAdminGroups(app core.App, organizationID string) ([]organizationSettingsAdminGroup, error) {
	groups := []organizationSettingsAdminGroup{}
	store := organizationPolicy.AdminRoles
	if store == nil {
		return groups, nil
	}
	held, err := store.Groups(app, organizationID)
	for _, group := range held {
		groups = append(groups, organizationSettingsAdminGroup{
			GroupID: group.GroupID, Name: group.Name, Role: group.Role, MemberCount: group.People,
		})
	}
	return groups, err
}
