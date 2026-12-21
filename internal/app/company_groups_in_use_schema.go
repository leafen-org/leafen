package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1003: the company's groups in use by the documents. An organization's
// owner names one whose people are its administrators
// (organization_admin_groups.go), and a workspace takes one as a group of its
// own (workspace_groups.go), so what reads who may see what follows a change
// of a company group as it follows one of a workspace's group: the windows a
// list of groups is read in (leafen_workspace_permission_group_revisions)
// and, where something there is shared with the group, the access revision
// and the sidebar's change feed.
//
// Only the list a group has in use counts. Its directory writes a new one
// beside it and then puts it in use with one change of the group, so the
// people written meanwhile move nothing. And on it only a place that hasn't
// run out (company_group_members_now.go): a login that gives a place for
// longer changes no one's access, one that gives a place back after its time
// does.
//
// A place that ran out counts one in the access revision while it is on the
// list (accessRevisionSQL), so the revision kept moves by as much as it goes,
// and by one more as it is given again.

const (
	organizationAdminGroupsTable = "leafen_organization_admin_groups"

	nativeCompanyGroupsInUseChecksum = "027e9935a02621c9683b58b9e9734dbc5812668cff30cb14fe978ef255ad8ef5"
)

// companyGroupPlacesSQL selects the workspaces where something is shared with
// the company group an expression names, going through every workspace of
// the server: 1003's, which 1010 replaced with companyGroupPeoplePlacesSQL.
func companyGroupPlacesSQL(group string) string {
	places := []string{}
	for _, table := range []string{"leafen_page_permissions", "leafen_database_shares", "leafen_teamspace_members"} {
		places = append(places, `SELECT [[named]].[[workspace_id]] FROM {{leafen_workspaces}} [[named_place]]
			CROSS JOIN {{`+table+`}} [[named]] ON [[named]].[[workspace_id]] = [[named_place]].[[id]]
				AND [[named]].[[principal_type]] = 'group' AND [[named]].[[principal_id]] = `+group)
	}
	return strings.Join(places, ` UNION `)
}

// companyGroupChangedSQL is a trigger's statements, as 1003 wrote them, for a
// company group whose people in the workspaces people selects changed.
func companyGroupChangedSQL(group, people string) string {
	shared := companyGroupPlacesSQL(group)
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

// companyGroupPersonPlacesSQL selects the workspaces a person is in.
func companyGroupPersonPlacesSQL(user string) string {
	return `SELECT [[workspace_id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] = ` + user + `
		UNION SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] = ` + user
}

// companyGroupPlaceKeptSQL is true of a place, a trigger's NEW or OLD, that
// hasn't run out, as companyGroupMemberKeptSQL has it.
func companyGroupPlaceKeptSQL(row string) string {
	return `(` + row + `.[[expires_at]] = 0 OR ` + row + `.[[expires_at]] > CAST(unixepoch('subsec') * 1000 AS INTEGER))`
}

// companyGroupsInUseTriggerSQL makes the triggers that follow who is on a
// company group's list in use and the group itself, each doing what changed
// writes for the group and the workspaces of the people it moved: 1003 wrote
// companyGroupChangedSQL, and 1010 the same found from those workspaces
// (company_group_places_schema.go).
func companyGroupsInUseTriggerSQL(changed func(group, people string) string) []string {
	return []string{
		`CREATE TRIGGER [[` + companyGroupsInUseTriggers[0] + `]] AFTER INSERT ON {{leafen_company_group_members}}
			WHEN ` + companyGroupPlaceKeptSQL("NEW") + `
				AND EXISTS (SELECT 1 FROM {{leafen_company_groups}} WHERE [[id]] = NEW.[[group_id]] AND [[active_generation]] = NEW.[[generation]])
			BEGIN ` + changed("NEW.[[group_id]]", companyGroupPersonPlacesSQL("NEW.[[user_id]]")) + ` END`,
		// A group deleted with its connection is gone before its people are.
		`CREATE TRIGGER [[` + companyGroupsInUseTriggers[1] + `]] AFTER DELETE ON {{leafen_company_group_members}}
			WHEN NOT ` + companyGroupPlaceKeptSQL("OLD") + `
				OR NOT EXISTS (SELECT 1 FROM {{leafen_company_groups}} WHERE [[id]] = OLD.[[group_id]] AND [[active_generation]] != OLD.[[generation]])
			BEGIN UPDATE {{leafen_access_revision}} SET [[revision]] = [[revision]] + 1
				WHERE [[singleton]] = 'access' AND NOT ` + companyGroupPlaceKeptSQL("OLD") + `;` +
			changed("OLD.[[group_id]]", companyGroupPersonPlacesSQL("OLD.[[user_id]]")) + ` END`,
		`CREATE TRIGGER [[` + companyGroupsInUseTriggers[2] + `]] AFTER UPDATE OF [[expires_at]] ON {{leafen_company_group_members}}
			WHEN ` + companyGroupPlaceKeptSQL("OLD") + ` != ` + companyGroupPlaceKeptSQL("NEW") + `
			BEGIN UPDATE {{leafen_access_revision}} SET [[revision]] = [[revision]] + 2 WHERE [[singleton]] = 'access';` +
			changed("NEW.[[group_id]]", companyGroupPersonPlacesSQL("NEW.[[user_id]]")) + ` END`,
		`CREATE TRIGGER [[` + companyGroupsInUseTriggers[3] + `]] AFTER UPDATE ON {{leafen_company_groups}}
			WHEN OLD.[[display_name]] IS NOT NEW.[[display_name]] OR OLD.[[deleted_at]] IS NOT NEW.[[deleted_at]]
				OR OLD.[[active_generation]] IS NOT NEW.[[active_generation]]
			BEGIN ` + changed("NEW.[[id]]", `SELECT [[place]].[[workspace_id]] FROM {{leafen_company_group_members}} [[on_list]]
				JOIN {{leafen_workspace_memberships}} [[place]] ON [[place]].[[user_id]] = [[on_list]].[[user_id]]
				WHERE [[on_list]].[[group_id]] = NEW.[[id]] AND [[on_list]].[[generation]] IN (OLD.[[active_generation]], NEW.[[active_generation]])
			UNION SELECT [[owned]].[[id]] FROM {{leafen_company_group_members}} [[on_list]]
				JOIN {{leafen_workspaces}} [[owned]] ON [[owned]].[[workspace_owner]] = [[on_list]].[[user_id]]
				WHERE [[on_list]].[[group_id]] = NEW.[[id]] AND [[on_list]].[[generation]] IN (OLD.[[active_generation]], NEW.[[active_generation]])`) + ` END`,
	}
}

var companyGroupsInUseTriggers = []string{
	"leafen_company_group_member_in_use_insert", "leafen_company_group_member_in_use_delete", "leafen_company_group_member_in_use_update",
	"leafen_company_group_in_use_update", "leafen_company_group_admin_gone",
}

func ensureNativeCompanyGroupsInUseSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{` + organizationAdminGroupsTable + `}} (
			[[organization_id]] TEXT NOT NULL REFERENCES {{leafen_organizations}} ([[id]]) ON DELETE CASCADE,
			[[group_id]] TEXT NOT NULL REFERENCES {{leafen_company_groups}} ([[id]]) ON DELETE CASCADE,
			[[role]] TEXT NOT NULL CHECK ([[role]] IN ('compliance', 'people', 'it', 'analytics', 'billing')),
			[[assigned_by]] TEXT NOT NULL DEFAULT '',
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
			PRIMARY KEY ([[organization_id]], [[group_id]], [[role]])
		)`,
		`CREATE INDEX [[idx_leafen_organization_admin_groups_group]] ON {{` + organizationAdminGroupsTable + `}} ([[group_id]], [[organization_id]])`,
	}
	statements = append(statements, companyGroupsInUseTriggerSQL(companyGroupChangedSQL)...)
	for _, statement := range append(statements,
		// A group its directory deleted makes no one an administrator, should
		// the directory bring it back too.
		`CREATE TRIGGER [[`+companyGroupsInUseTriggers[4]+`]] AFTER UPDATE OF [[deleted_at]] ON {{leafen_company_groups}}
			WHEN NEW.[[deleted_at]] != 0
			BEGIN DELETE FROM {{`+organizationAdminGroupsTable+`}} WHERE [[group_id]] = NEW.[[id]]; END`,
	) {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	// A share by the API could name any ID, and one that named a company
	// group reached no one and showed its ID for a name. It goes rather than
	// open what it names to the group's people as the server is upgraded.
	for _, table := range []string{"leafen_page_permissions", "leafen_database_shares"} {
		if _, err := app.DB().NewQuery(`DELETE FROM {{` + table + `}}
			WHERE [[principal_type]] = 'group' AND [[principal_id]] IN (SELECT [[id]] FROM {{leafen_company_groups}})`).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, organizationAdminGroupsTable); err != nil {
		return err
	}
	return validateNativeCompanyGroupsInUseSchema(app)
}

func validateNativeCompanyGroupsInUseSchema(app core.App) error {
	var tables, triggers int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'table' AND [[name]] = '` +
		organizationAdminGroupsTable + `'`).Row(&tables); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] IN ('` +
		strings.Join(companyGroupsInUseTriggers, `','`) + `')`).Row(&triggers); err != nil {
		return err
	}
	if tables != 1 || triggers != len(companyGroupsInUseTriggers) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
