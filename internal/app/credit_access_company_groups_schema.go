package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1007: a credit access policy is assigned to a company group too. The
// assignments named their group by a key on the groups a workspace's owners
// make, so a company's group, which is there of itself
// (workspace_groups.go), was refused. No key can name a row of either of two
// tables, so the table is made again without it, every assignment as it was
// with its row id, and what the key did is the triggers': an assignment names
// a group that is there, and goes with it — one of the workspace's own
// deleted, one of the company's that its directory, its sign-ins or an
// administrator deleted, or one whose sign-in connection was taken away. A
// group renamed keeps its assignments, which name it by its ID.

const (
	creditAccessAssignmentsTable = "leafen_notion_credit_access_assignments"

	nativeCreditAccessCompanyGroupsChecksum = "4933be2e2f95d08215d0f31884f86f7718a523d021a29200719831c92d6f8386"

	creditAccessAssignmentColumns = `[[id]], [[workspace_id]], [[policy_id]], [[selector_type]], [[user_id]], [[group_id]],
		[[scim_attribute]], [[scim_value]], [[version]], [[created_at]], [[updated_at]]`
)

// creditAccessGroupTriggers do what the key on an assignment's group did, for
// a group of either kind.
var creditAccessGroupTriggers = []string{
	"leafen_credit_access_assignment_group_insert", "leafen_credit_access_assignment_group_update",
	"leafen_credit_access_group_gone", "leafen_credit_access_company_group_delete", "leafen_credit_access_company_group_gone",
}

// creditAccessAssignmentTriggers are the table's own, which went with it.
var creditAccessAssignmentTriggers = []string{
	"leafen_credit_access_assignment_insert", "leafen_credit_access_assignment_update", "leafen_credit_access_assignment_delete",
}

func ensureNativeCreditAccessCompanyGroupsSchema(app core.App) error {
	run := func(statements ...string) error {
		for _, statement := range statements {
			if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
				return err
			}
		}
		return nil
	}
	// The table is made under its own name rather than renamed to it: the
	// triggers of other tables that name it stay as they are, and a rename
	// refuses while they name a table that isn't there.
	if err := run(
		`CREATE TABLE {{leafen_notion_credit_access_assignments_moving}} AS
			SELECT [[rowid]] AS [[moving_rowid]], `+creditAccessAssignmentColumns+` FROM {{`+creditAccessAssignmentsTable+`}}`,
		`DROP TABLE {{`+creditAccessAssignmentsTable+`}}`,
		`CREATE TABLE {{`+creditAccessAssignmentsTable+`}} (
			[[id]] TEXT PRIMARY KEY NOT NULL CHECK (length([[id]]) = 15),
			[[workspace_id]] TEXT NOT NULL,
			[[policy_id]] TEXT NOT NULL,
			[[selector_type]] TEXT NOT NULL CHECK ([[selector_type]] IN
				('all_space_members', 'user', 'space_permission_group', 'scim_attribute')),
			[[user_id]] TEXT,
			[[group_id]] TEXT,
			[[scim_attribute]] TEXT CHECK ([[scim_attribute]] IS NULL OR [[scim_attribute]] IN
				('cost_center', 'department', 'division', 'user_type')),
			[[scim_value]] TEXT CHECK ([[scim_value]] IS NULL OR length([[scim_value]]) BETWEEN 1 AND 1024),
			[[version]] INTEGER NOT NULL CHECK ([[version]] >= 1),
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
			[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] >= [[created_at]]),
			CHECK (([[selector_type]] = 'all_space_members' AND [[user_id]] IS NULL AND [[group_id]] IS NULL
					AND [[scim_attribute]] IS NULL AND [[scim_value]] IS NULL) OR
				([[selector_type]] = 'user' AND length([[user_id]]) = 15 AND [[group_id]] IS NULL
					AND [[scim_attribute]] IS NULL AND [[scim_value]] IS NULL) OR
				([[selector_type]] = 'space_permission_group' AND length([[group_id]]) = 15 AND [[user_id]] IS NULL
					AND [[scim_attribute]] IS NULL AND [[scim_value]] IS NULL) OR
				([[selector_type]] = 'scim_attribute' AND [[scim_attribute]] IS NOT NULL AND [[scim_value]] IS NOT NULL
					AND [[user_id]] IS NULL AND [[group_id]] IS NULL)),
			FOREIGN KEY ([[workspace_id]]) REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			FOREIGN KEY ([[policy_id]]) REFERENCES {{leafen_notion_credit_access_policies}} ([[id]]) ON DELETE CASCADE,
			FOREIGN KEY ([[user_id]]) REFERENCES {{users}} ([[id]]) ON DELETE CASCADE
		)`,
		`INSERT INTO {{`+creditAccessAssignmentsTable+`}} ([[rowid]], `+creditAccessAssignmentColumns+`)
			SELECT [[moving_rowid]], `+creditAccessAssignmentColumns+` FROM {{leafen_notion_credit_access_assignments_moving}}`,
	); err != nil {
		return err
	}
	// As many as there were, each as it was; else none of this stands, and the
	// server's data is as before the upgrade.
	const before, after = `SELECT [[moving_rowid]], ` + creditAccessAssignmentColumns + ` FROM {{leafen_notion_credit_access_assignments_moving}}`,
		`SELECT [[rowid]], ` + creditAccessAssignmentColumns + ` FROM {{` + creditAccessAssignmentsTable + `}}`
	var held, moved, lost, changed int64
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM {{leafen_notion_credit_access_assignments_moving}}), (SELECT COUNT(*) FROM {{`+creditAccessAssignmentsTable+`}}),
		(SELECT COUNT(*) FROM (`+before+` EXCEPT `+after+`)), (SELECT COUNT(*) FROM (`+after+` EXCEPT `+before+`))`).
		Row(&held, &moved, &lost, &changed); err != nil {
		return err
	}
	if moved != held || lost != 0 || changed != 0 {
		return fmt.Errorf("the credit access assignments didn't move whole: %d of %d moved, %d lost and %d changed", moved, held, lost, changed)
	}
	if err := run(append([]string{
		`DROP TABLE {{leafen_notion_credit_access_assignments_moving}}`,
		`CREATE UNIQUE INDEX [[idx_leafen_credit_access_assignment_selector]]
			ON {{` + creditAccessAssignmentsTable + `}} ([[workspace_id]], [[selector_type]],
				ifnull([[user_id]], ''), ifnull([[group_id]], ''), ifnull([[scim_attribute]], ''), ifnull([[scim_value]], ''))`,
		`CREATE INDEX [[idx_leafen_credit_access_assignment_policy]] ON {{` + creditAccessAssignmentsTable + `}} ([[policy_id]], [[id]])`,
		`CREATE INDEX [[idx_leafen_credit_access_assignment_user]] ON {{` + creditAccessAssignmentsTable + `}} ([[user_id]], [[workspace_id]])`,
		`CREATE INDEX [[idx_leafen_credit_access_assignment_group]] ON {{` + creditAccessAssignmentsTable + `}} ([[group_id]])`,
	}, creditAccessTriggerStatements()...)...); err != nil {
		return err
	}
	if err := trackInstanceProductExportSourceRevisions(app, creditAccessAssignmentsTable); err != nil {
		return err
	}
	return validateNativeCreditAccessCompanyGroupsSchema(app)
}

func creditAccessTriggerStatements() []string {
	statements := []string{}
	for index, event := range []struct{ name, row string }{{"INSERT", "NEW"}, {"UPDATE", "OLD"}, {"DELETE", "OLD"}} {
		statements = append(statements, `CREATE TRIGGER [[`+creditAccessAssignmentTriggers[index]+`]] AFTER `+event.name+` ON {{`+creditAccessAssignmentsTable+`}} BEGIN
			UPDATE {{leafen_notion_credit_access_revisions}} SET [[revision]] = [[revision]] + 1
			WHERE [[workspace_id]] = `+event.row+`.[[workspace_id]];
		END`)
	}
	// A group that is there: the workspace's own, or the company's. Whether one
	// of the workspace's people is on a company group is asked as it is assigned
	// (assertNotionCreditAccessSelectorTarget): the last of them may go later,
	// and come back.
	missing := `NEW.[[group_id]] IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_permission_groups}}
				WHERE [[id]] = NEW.[[group_id]] AND [[workspace_id]] = NEW.[[workspace_id]] AND [[deleted_at]] IS NULL)
			AND NOT EXISTS (SELECT 1 FROM {{leafen_company_groups}} WHERE [[id]] = NEW.[[group_id]] AND [[deleted_at]] = 0)`
	refused := `BEGIN SELECT RAISE(ABORT, 'LEAFEN_CREDIT_ACCESS_GROUP_INVALID'); END`
	gone := func(row string) string {
		return `BEGIN DELETE FROM {{` + creditAccessAssignmentsTable + `}} WHERE [[group_id]] = ` + row + `.[[id]]; END`
	}
	return append(statements,
		`CREATE TRIGGER [[`+creditAccessGroupTriggers[0]+`]] BEFORE INSERT ON {{`+creditAccessAssignmentsTable+`}} WHEN `+missing+` `+refused,
		`CREATE TRIGGER [[`+creditAccessGroupTriggers[1]+`]] BEFORE UPDATE OF [[group_id]], [[workspace_id]] ON {{`+creditAccessAssignmentsTable+`}} WHEN `+missing+` `+refused,
		`CREATE TRIGGER [[`+creditAccessGroupTriggers[2]+`]] AFTER DELETE ON {{leafen_workspace_permission_groups}} `+gone("OLD"),
		`CREATE TRIGGER [[`+creditAccessGroupTriggers[3]+`]] AFTER UPDATE OF [[deleted_at]] ON {{leafen_company_groups}} WHEN NEW.[[deleted_at]] != 0 `+gone("NEW"),
		`CREATE TRIGGER [[`+creditAccessGroupTriggers[4]+`]] AFTER DELETE ON {{leafen_company_groups}} `+gone("OLD"),
	)
}

func validateNativeCreditAccessCompanyGroupsSchema(app core.App) error {
	if err := requireTableColumns(app, creditAccessAssignmentsTable, []string{"id", "workspace_id", "policy_id", "selector_type", "user_id", "group_id",
		"scim_attribute", "scim_value", "version", "created_at", "updated_at"}); err != nil {
		return err
	}
	named := strings.Join(append(append([]string{}, creditAccessGroupTriggers...), creditAccessAssignmentTriggers...), `', '`)
	var keys, groupKeys, triggers, indexes, left int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM pragma_foreign_key_list('`+creditAccessAssignmentsTable+`')),
		(SELECT COUNT(*) FROM pragma_foreign_key_list('`+creditAccessAssignmentsTable+`') WHERE [[from]] = 'group_id'),
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] IN ('`+named+`')),
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[tbl_name]] = '`+creditAccessAssignmentsTable+`' AND [[name]] LIKE 'idx\_%' ESCAPE '\'),
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[name]] = 'leafen_notion_credit_access_assignments_moving')`).
		Row(&keys, &groupKeys, &triggers, &indexes, &left); err != nil {
		return err
	}
	if keys != 3 || groupKeys != 0 || triggers != len(creditAccessGroupTriggers)+len(creditAccessAssignmentTriggers) || indexes != 4 || left != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
