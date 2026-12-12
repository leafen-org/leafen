package app

import (
	"errors"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's SCIM user list reads its members a page at a time from
// an index of their memberships (enterprise_scim_list_access_schema.go), whose
// count is the list's totalResults. A membership taken away by any path —
// its person deleting their account, an administrator deleting it, the
// organization removing them, their workspaces deleted with it — leaves that
// index at the one boundary every path goes through: a trigger on the
// memberships' deletion takes it out of the organization's user lists, its
// count and the prefix tree its pages are found by. Before, only SCIM's own
// writes kept the index, so a deleted account stayed counted: totalResults
// said two where the list returned one, and a provider paging by it found an
// empty page. The migration takes out what such deletions left.

const scimListAccessMembershipGoneTrigger = "leafen_scim_list_access_membership_gone"

// scimListAccessUserLists is the SQL of the organization's SCIM user lists,
// the organization named by the given expression.
func scimListAccessUserLists(organization string) string {
	return `SELECT [[list_id]] FROM {{leafen_scim_list_access_state}}
		WHERE [[organization_id]] = ` + organization + ` AND [[resource_type]] = 'user'`
}

// scimListAccessMaxPrefix is the longest resource id whose every prefix the
// tree update names one by one, each found by the tree's key; a longer one's
// deeper prefixes are compared in full.
const scimListAccessMaxPrefix = 64

// scimListAccessLeaveStatements take the membership the expression id names
// out of the user lists the expression lists names: the tree under it, the
// lists' counts and its entries, then a tree or list left empty.
func scimListAccessLeaveStatements(id, lists string) []string {
	prefixes := make([]string, 0, scimListAccessMaxPrefix)
	for depth := 1; depth <= scimListAccessMaxPrefix; depth++ {
		prefixes = append(prefixes, "substr("+id+", 1, "+strconv.Itoa(depth)+")")
	}
	held := `[[list_id]] IN (SELECT [[list_id]] FROM {{leafen_scim_list_access_entries}}
			WHERE [[resource_id]] = ` + id + ` AND [[list_id]] IN (` + lists + `))`
	return []string{
		`UPDATE {{leafen_scim_list_access_tree}}
		SET [[active_count]] = [[active_count]] - 1,
			[[terminal_count]] = [[terminal_count]] - CASE WHEN [[prefix]] = ` + id + ` THEN 1 ELSE 0 END
		WHERE ` + held + ` AND ([[prefix]] IN (` + strings.Join(prefixes, ", ") + `)
			OR (length([[prefix]]) > ` + strconv.Itoa(scimListAccessMaxPrefix) + ` AND substr(` + id + `, 1, length([[prefix]])) = [[prefix]]))`,
		`UPDATE {{leafen_scim_list_access_state}} SET [[total]] = [[total]] - 1 WHERE ` + held,
		`DELETE FROM {{leafen_scim_list_access_entries}} WHERE [[resource_id]] = ` + id + ` AND [[list_id]] IN (` + lists + `)`,
		`DELETE FROM {{leafen_scim_list_access_tree}} WHERE [[active_count]] = 0 AND [[list_id]] IN (` + lists + `)`,
		`DELETE FROM {{leafen_scim_list_access_state}} WHERE [[total]] = 0 AND [[list_id]] IN (` + lists + `)`,
	}
}

// ensureSCIMListAccessMembershipGone makes the trigger and takes out of the
// lists what deleted memberships left in them.
func ensureSCIMListAccessMembershipGone(app core.App) error {
	statements := scimListAccessLeaveStatements("OLD.[[id]]", scimListAccessUserLists("OLD.[[organization]]"))
	if _, err := app.DB().NewQuery(`CREATE TRIGGER IF NOT EXISTS {{` + scimListAccessMembershipGoneTrigger + `}}
		AFTER DELETE ON {{leafen_organization_memberships}}
		BEGIN ` + strings.Join(statements, "; ") + `; END`).Execute(); err != nil {
		return err
	}
	left := []struct {
		OrganizationID string `db:"organization_id"`
		ResourceID     string `db:"resource_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[list]].[[organization_id]], [[entry]].[[resource_id]]
		FROM {{leafen_scim_list_access_entries}} [[entry]]
		JOIN {{leafen_scim_list_access_state}} [[list]] ON [[list]].[[list_id]] = [[entry]].[[list_id]]
		WHERE [[list]].[[resource_type]] = 'user' AND NOT EXISTS (
			SELECT 1 FROM {{leafen_organization_memberships}} [[membership]] WHERE [[membership]].[[id]] = [[entry]].[[resource_id]])
		ORDER BY [[list]].[[organization_id]], [[entry]].[[resource_id]]`).All(&left); err != nil {
		return err
	}
	for _, gone := range left {
		for _, statement := range scimListAccessLeaveStatements("{:resourceId}", scimListAccessUserLists("{:organizationId}")) {
			if _, err := app.DB().NewQuery(statement).Bind(dbx.Params{
				"resourceId": gone.ResourceID, "organizationId": gone.OrganizationID,
			}).Execute(); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateSCIMListAccessMembershipGone checks the trigger is there and no
// user list holds a membership that is gone. It stands down once 948 moved
// the lists to the SSO connections' people, whose own trigger keeps them.
func validateSCIMListAccessMembershipGone(app core.App) error {
	if moved, err := productMigrationRecorded(app, nativeSSOSCIMDirectoriesVersion, nativeSSOSCIMDirectoriesName); err != nil || moved {
		return err
	}
	found, left := 0, 0
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = {:trigger}),
		(SELECT COUNT(*) FROM {{leafen_scim_list_access_entries}} [[entry]]
			JOIN {{leafen_scim_list_access_state}} [[list]] ON [[list]].[[list_id]] = [[entry]].[[list_id]]
			WHERE [[list]].[[resource_type]] = 'user' AND NOT EXISTS (
				SELECT 1 FROM {{leafen_organization_memberships}} [[membership]] WHERE [[membership]].[[id]] = [[entry]].[[resource_id]]))`).
		Bind(dbx.Params{"trigger": scimListAccessMembershipGoneTrigger}).Row(&found, &left); err != nil {
		return err
	}
	if found != 1 || left != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
