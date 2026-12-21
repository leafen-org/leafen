package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1010: what a change of a company group's people tells is found from the
// workspaces of the people it moved. A company group is in a workspace only
// with that workspace's people on it, and reaches only them there
// (workspace_groups.go), so someone coming on a group or leaving it changes
// nothing in a workspace they aren't in, whatever is shared with the group
// there. 1003 looked for what was shared with the group in every workspace
// of the server, four times for each place on a list that came or went: a
// directory deleted with its people, a day's places running out or an
// administrator's list saved took the server's one write for as long as the
// server had workspaces, for each of them. Now each place looks only in its
// person's workspaces, and each of the three tables there by the workspace's
// index of who things are shared with.

// companyGroupPeoplePlacesSQL selects, of the workspaces people selects (a
// column workspace_id), those where something is shared with the company
// group an expression names: a page, a database or a teamspace.
func companyGroupPeoplePlacesSQL(group, people string) string {
	shared := []string{}
	for _, table := range []string{"leafen_page_permissions", "leafen_database_shares", "leafen_teamspace_members"} {
		shared = append(shared, `EXISTS (SELECT 1 FROM {{`+table+`}} [[named]]
			WHERE [[named]].[[workspace_id]] = [[their_place]].[[workspace_id]]
				AND [[named]].[[principal_type]] = 'group' AND [[named]].[[principal_id]] = `+group+`)`)
	}
	return `SELECT [[their_place]].[[workspace_id]] FROM (` + people + `) [[their_place]] WHERE ` + strings.Join(shared, ` OR `)
}

// companyGroupPeopleChangedSQL is a trigger's statements for a company group
// whose people in the workspaces people selects changed: those workspaces'
// lists of groups, and where something there is shared with the group, the
// access revision and those workspaces' sidebars.
func companyGroupPeopleChangedSQL(group, people string) string {
	shared := companyGroupPeoplePlacesSQL(group, people)
	return `
		UPDATE {{leafen_workspace_permission_group_revisions}} SET [[revision]] = [[revision]] + 1 WHERE [[workspace_id]] IN (` + people + `);
		UPDATE {{leafen_access_revision}} SET [[revision]] = [[revision]] + 1 WHERE [[singleton]] = 'access' AND EXISTS (` + shared + `);
		UPDATE {{leafen_workspace_content_revisions}} SET [[page_list_revision]] = [[page_list_revision]] + 1 WHERE [[workspace_id]] IN (` + shared + `);
		UPDATE {{leafen_page_list_change_sequence}} SET [[seq]] = [[seq]] + 1 WHERE [[singleton]] = 'pages' AND EXISTS (` + shared + `);
		INSERT INTO {{leafen_page_list_changes}} ([[workspace_id]], [[page_id]], [[seq]], [[subtree_seq]])
			SELECT [[changed_workspace]].[[id]], '', [[sequence]].[[seq]], 0
			FROM {{leafen_page_list_change_sequence}} [[sequence]]
			JOIN {{leafen_workspaces}} [[changed_workspace]] ON [[changed_workspace]].[[id]] IN (` + shared + `)
				AND [[changed_workspace]].[[deletion_job_id]] = ''
			WHERE [[sequence]].[[singleton]] = 'pages'
			ON CONFLICT ([[workspace_id]], [[page_id]]) DO UPDATE SET
				[[seq]] = excluded.[[seq]], [[subtree_seq]] = MAX([[subtree_seq]], excluded.[[subtree_seq]]);`
}

func ensureNativeCompanyGroupPlacesByPeopleSchema(app core.App) error {
	for _, trigger := range companyGroupsInUseTriggers[:4] {
		if _, err := app.DB().NewQuery(`DROP TRIGGER IF EXISTS [[` + trigger + `]]`).Execute(); err != nil {
			return err
		}
	}
	for _, statement := range companyGroupsInUseTriggerSQL(companyGroupPeopleChangedSQL) {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeCompanyGroupPlacesByPeopleSchema(app)
}

func validateNativeCompanyGroupPlacesByPeopleSchema(app core.App) error {
	var found int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] IN ('` +
		strings.Join(companyGroupsInUseTriggers[:4], `','`) + `') AND [[sql]] LIKE '%their_place%' AND [[sql]] NOT LIKE '%named_place%'`).
		Row(&found); err != nil {
		return err
	}
	if found != 4 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
