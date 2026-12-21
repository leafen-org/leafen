package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1002: how a company group is filled, and what shows it. Beside a SCIM
// directory and an administrator's own list, a connection's sign-in may say
// the groups of whoever signs in (source claim, sso_groups_claim.go), each
// place on such a group's list good until a time of its own. A group keeps
// when its source last matched it, and every change of its list is kept —
// who came on and who went, by what. A connection keeps when its directory
// and its sign-ins last said anything of groups, and what of late couldn't
// be taken.
//
// A person of a directory keeps the userName it sent them by where that isn't
// their email address, as authentik and Microsoft Entra ID may send it.
//
// The groups' table is made again for the new source, its rows as they were
// with their row ids, and its lists with them, which a table dropped on its
// own would have taken along.

const nativeSSODirectoryGroupsChecksum = "362e9d3c84ed8abbfd52f34392cb9c6159f27b4a3e888a8d91e628c498652360"

const (
	companyGroupChangesTable    = "leafen_company_group_changes"
	ssoGroupsClaimsTable        = "leafen_sso_groups_claims"
	ssoDirectoryReceiptsTable   = "leafen_sso_directory_receipts"
	ssoDirectoryProblemsTable   = "leafen_sso_directory_problems"
	companyGroupMemberUntilName = "idx_leafen_company_group_members_expires"

	companyGroupColumnsBefore1002 = `[[id]], [[connection_id]], [[source]], [[display_name]], [[normalized_name]], [[external_id]],
		[[active_generation]], [[current_payload_hash]], [[deleted_at]], [[created_by]], [[created_at]], [[updated_at]]`
	companyGroupMemberColumnsBefore1002 = `[[group_id]], [[generation]], [[user_id]], [[created_at]]`
)

func ensureNativeSSODirectoryGroupsSchema(app core.App) error {
	run := func(statements ...string) error {
		for _, statement := range statements {
			if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
				return err
			}
		}
		return nil
	}
	var groups, members int64
	count := `SELECT (SELECT COUNT(*) FROM {{leafen_company_groups}}), (SELECT COUNT(*) FROM {{leafen_company_group_members}})`
	if err := app.DB().NewQuery(count).Row(&groups, &members); err != nil {
		return err
	}
	if err := run(
		`CREATE TABLE {{leafen_company_group_members_moving}} AS
			SELECT [[rowid]] AS [[moving_rowid]], `+companyGroupMemberColumnsBefore1002+` FROM {{leafen_company_group_members}}`,
		`DROP TABLE {{leafen_company_group_members}}`,
		`CREATE TABLE {{leafen_company_groups_next}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[source]] TEXT NOT NULL CHECK ([[source]] IN ('scim', 'claim', 'admin')),
			[[display_name]] TEXT NOT NULL CHECK (length(trim([[display_name]])) > 0),
			[[normalized_name]] TEXT NOT NULL,
			[[external_id]] TEXT NOT NULL DEFAULT '',
			[[active_generation]] INTEGER NOT NULL CHECK ([[active_generation]] >= 0),
			[[current_payload_hash]] TEXT NOT NULL DEFAULT ''
				CHECK ([[current_payload_hash]] = '' OR length([[current_payload_hash]]) = 64),
			[[deleted_at]] INTEGER NOT NULL DEFAULT 0,
			[[created_by]] TEXT NOT NULL DEFAULT '',
			[[created_at]] INTEGER NOT NULL,
			[[updated_at]] INTEGER NOT NULL,
			[[synced_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[synced_at]] >= 0)
		)`,
		`INSERT INTO {{leafen_company_groups_next}} ([[rowid]], `+companyGroupColumnsBefore1002+`, [[synced_at]])
			SELECT [[rowid]], `+companyGroupColumnsBefore1002+`, [[updated_at]] FROM {{leafen_company_groups}}`,
		`DROP TABLE {{leafen_company_groups}}`,
		`ALTER TABLE {{leafen_company_groups_next}} RENAME TO {{leafen_company_groups}}`,
		`CREATE UNIQUE INDEX [[idx_leafen_company_groups_connection_name]] ON {{leafen_company_groups}} ([[connection_id]], [[display_name]])
			WHERE [[deleted_at]] = 0`,
		`CREATE INDEX [[idx_leafen_company_groups_connection_external]] ON {{leafen_company_groups}} ([[connection_id]], [[external_id]], [[id]])`,
		`CREATE TABLE {{leafen_company_group_members}} (
			[[group_id]] TEXT NOT NULL REFERENCES {{leafen_company_groups}} ([[id]]) ON DELETE CASCADE,
			[[generation]] INTEGER NOT NULL CHECK ([[generation]] > 0),
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[created_at]] INTEGER NOT NULL,
			[[expires_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[expires_at]] >= 0),
			PRIMARY KEY ([[group_id]], [[generation]], [[user_id]])
		)`,
		`INSERT INTO {{leafen_company_group_members}} ([[rowid]], `+companyGroupMemberColumnsBefore1002+`)
			SELECT [[moving_rowid]], `+companyGroupMemberColumnsBefore1002+` FROM {{leafen_company_group_members_moving}}`,
		`DROP TABLE {{leafen_company_group_members_moving}}`,
		`CREATE INDEX [[idx_leafen_company_group_members_user]] ON {{leafen_company_group_members}} ([[user_id]], [[group_id]], [[generation]])`,
		`CREATE INDEX [[idx_leafen_company_group_members_added]]
			ON {{leafen_company_group_members}} ([[group_id]], [[generation]], [[created_at]], [[user_id]])`,
		`CREATE INDEX [[`+companyGroupMemberUntilName+`]] ON {{leafen_company_group_members}} ([[expires_at]]) WHERE [[expires_at]] > 0`,
	); err != nil {
		return err
	}
	var movedGroups, movedMembers int64
	if err := app.DB().NewQuery(count).Row(&movedGroups, &movedMembers); err != nil {
		return err
	}
	if movedGroups != groups || movedMembers != members {
		return fmt.Errorf("the company's groups didn't move whole: %d groups and %d places, %d and %d moved", groups, members, movedGroups, movedMembers)
	}
	if err := run(companyGroupTriggers1002()...); err != nil {
		return err
	}
	if err := run(
		`ALTER TABLE {{leafen_sso_people}} ADD COLUMN [[user_name]] TEXT NOT NULL DEFAULT '' CHECK (length([[user_name]]) <= 1024)`,
		`CREATE UNIQUE INDEX [[idx_leafen_sso_people_user_name]] ON {{leafen_sso_people}} ([[connection_id]], lower([[user_name]])) WHERE [[user_name]] <> ''`,
		// What changed a group's list, kept as the server's audit log is: the
		// group and the person by their ids, whether or not they are there still.
		`CREATE TABLE {{leafen_company_group_changes}} (
			[[id]] INTEGER PRIMARY KEY AUTOINCREMENT,
			[[group_id]] TEXT NOT NULL,
			[[connection_id]] TEXT NOT NULL,
			[[change]] TEXT NOT NULL CHECK ([[change]] IN ('made', 'renamed', 'deleted', 'joined', 'left', 'taken_over')),
			[[source]] TEXT NOT NULL CHECK ([[source]] IN ('scim', 'claim', 'admin', 'expiry')),
			[[user_id]] TEXT NOT NULL DEFAULT '',
			[[actor_id]] TEXT NOT NULL DEFAULT '',
			[[detail]] TEXT NOT NULL DEFAULT '',
			[[operation_id]] TEXT NOT NULL DEFAULT '',
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0)
		)`,
		`CREATE INDEX [[idx_leafen_company_group_changes_group]] ON {{leafen_company_group_changes}} ([[group_id]], [[id]])`,
		`CREATE INDEX [[idx_leafen_company_group_changes_operation]] ON {{leafen_company_group_changes}} ([[operation_id]], [[change]])
			WHERE [[operation_id]] <> ''`,
		`CREATE TABLE {{leafen_sso_groups_claims}} (
			[[connection_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[enabled]] INTEGER NOT NULL DEFAULT 0 CHECK ([[enabled]] IN (0, 1)),
			[[claim]] TEXT NOT NULL DEFAULT 'groups' CHECK (length(trim([[claim]])) BETWEEN 1 AND 200),
			[[prefix]] TEXT NOT NULL DEFAULT '' CHECK (length([[prefix]]) <= 200),
			[[valid_days]] INTEGER NOT NULL DEFAULT 180 CHECK ([[valid_days]] BETWEEN 1 AND 365),
			[[revision]] INTEGER NOT NULL DEFAULT 1 CHECK ([[revision]] > 0),
			[[updated_by]] TEXT NOT NULL DEFAULT '',
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
			[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] >= 0)
		)`,
		`CREATE TABLE {{leafen_sso_directory_receipts}} (
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[source]] TEXT NOT NULL CHECK ([[source]] IN ('scim', 'claim')),
			[[received_at]] INTEGER NOT NULL CHECK ([[received_at]] >= 0),
			PRIMARY KEY ([[connection_id]], [[source]])
		) WITHOUT ROWID`,
		`CREATE TABLE {{leafen_sso_directory_problems}} (
			[[id]] INTEGER PRIMARY KEY AUTOINCREMENT,
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[source]] TEXT NOT NULL CHECK ([[source]] IN ('scim', 'claim')),
			[[code]] TEXT NOT NULL CHECK (length([[code]]) BETWEEN 1 AND 64),
			[[operation]] TEXT NOT NULL DEFAULT '',
			[[detail]] TEXT NOT NULL DEFAULT '',
			[[times]] INTEGER NOT NULL DEFAULT 1 CHECK ([[times]] > 0),
			[[first_at]] INTEGER NOT NULL CHECK ([[first_at]] >= 0),
			[[last_at]] INTEGER NOT NULL CHECK ([[last_at]] >= [[first_at]]),
			UNIQUE ([[connection_id]], [[source]], [[code]], [[operation]], [[detail]])
		)`,
		`CREATE INDEX [[idx_leafen_sso_directory_problems_last]] ON {{leafen_sso_directory_problems}} ([[connection_id]], [[source]], [[last_at]])`,
	); err != nil {
		return err
	}
	if err := trackInstanceProductExportSourceRevisions(app, companyGroupsTable, companyGroupMembersTable, ssoGroupsClaimsTable); err != nil {
		return err
	}
	return validateNativeSSODirectoryGroupsSchema(app)
}

// companyGroupTriggers1002 are what tells the organizations using a group
// that it changed, as 949 and 964 made them. A place on a list kept for
// longer, as a sign-in renews it, changes nothing they show.
func companyGroupTriggers1002() []string {
	told := func(where string) string {
		return `UPDATE {{leafen_organization_policy_state}} SET [[settings_revision]] = [[settings_revision]] + 1 WHERE [[organization_id]] IN (` + where + `)`
	}
	using := func(row, more string) string {
		return told(`SELECT [[membership]].[[organization]] FROM {{leafen_company_group_members}} [[link]]
			JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[user]] = [[link]].[[user_id]]
			WHERE [[link]].[[group_id]] = ` + row + `.[[id]]` + more)
	}
	of := func(row string) string {
		return told(`SELECT [[organization]] FROM {{leafen_organization_memberships}} WHERE [[user]] = ` + row + `.[[user_id]]`)
	}
	return []string{
		`CREATE TRIGGER [[` + companyGroupsTable + `_settings_INSERT]] AFTER INSERT ON {{` + companyGroupsTable + `}} BEGIN ` + using("NEW", "") + `; END`,
		`CREATE TRIGGER [[` + companyGroupsSettingsUpdateTrigger + `]] AFTER UPDATE ON {{` + companyGroupsTable + `}}
			WHEN OLD.[[display_name]] IS NOT NEW.[[display_name]] OR OLD.[[deleted_at]] IS NOT NEW.[[deleted_at]]
			BEGIN ` + using("NEW", ` AND [[link]].[[generation]] = OLD.[[active_generation]]`) + `; END`,
		`CREATE TRIGGER [[` + companyGroupsTable + `_settings_DELETE]] AFTER DELETE ON {{` + companyGroupsTable + `}} BEGIN ` + using("OLD", "") + `; END`,
		`CREATE TRIGGER [[` + companyGroupMembersTable + `_settings_INSERT]] AFTER INSERT ON {{` + companyGroupMembersTable + `}} BEGIN ` + of("NEW") + `; END`,
		`CREATE TRIGGER [[` + companyGroupMembersTable + `_settings_UPDATE]] AFTER UPDATE OF [[group_id]], [[generation]], [[user_id]] ON {{` + companyGroupMembersTable + `}}
			BEGIN ` + of("NEW") + `; END`,
		`CREATE TRIGGER [[` + companyGroupMembersTable + `_settings_DELETE]] AFTER DELETE ON {{` + companyGroupMembersTable + `}} BEGIN ` + of("OLD") + `; END`,
	}
}

func validateNativeSSODirectoryGroupsSchema(app core.App) error {
	for table, columns := range map[string][]string{
		companyGroupsTable:        {"id", "connection_id", "source", "display_name", "external_id", "active_generation", "deleted_at", "synced_at"},
		ssoPeopleTable:            {"id", "connection_id", "user_id", "user_name"},
		companyGroupMembersTable:  {"group_id", "generation", "user_id", "created_at", "expires_at"},
		companyGroupChangesTable:  {"id", "group_id", "connection_id", "change", "source", "user_id", "actor_id", "detail", "operation_id", "created_at"},
		ssoGroupsClaimsTable:      {"connection_id", "enabled", "claim", "prefix", "valid_days", "revision"},
		ssoDirectoryReceiptsTable: {"connection_id", "source", "received_at"},
		ssoDirectoryProblemsTable: {"id", "connection_id", "source", "code", "operation", "detail", "times", "first_at", "last_at"},
	} {
		if err := requireTableColumns(app, table, columns); err != nil {
			return err
		}
	}
	var definition string
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM sqlite_master WHERE [[type]] = 'table' AND [[name]] = 'leafen_company_groups'`).Row(&definition); err != nil {
		return err
	}
	var triggers, indexes, left int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[tbl_name]] IN ('leafen_company_groups', 'leafen_company_group_members')
			AND [[name]] LIKE '%\_settings\_%' ESCAPE '\'),
		(SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] IN ('idx_leafen_company_groups_connection_name',
			'idx_leafen_company_groups_connection_external', 'idx_leafen_company_group_members_user', 'idx_leafen_company_group_members_added',
			'`+companyGroupMemberUntilName+`')),
		(SELECT COUNT(*) FROM sqlite_master WHERE [[name]] IN ('leafen_company_groups_next', 'leafen_company_group_members_moving'))`).
		Row(&triggers, &indexes, &left); err != nil {
		return err
	}
	if !strings.Contains(definition, "'claim'") || triggers != 6 || indexes != 5 || left != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
