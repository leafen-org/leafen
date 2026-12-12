package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 949: the company's groups and its managed people are the server's, under
// the SSO connection whose domains or directory they come from.
//
// A company group is a list of people, not a permission: one a connection's
// directory sends, or one its administrators make (source). Its members are
// accounts, so every service of the server can use the list its own way —
// the documents as an organization's groups, of its members on the list. The groups a
// directory sent move here with their ids, so the grants and shares naming
// them stay as they are, and their members by the accounts their
// memberships named.
//
// Managed people's suspensions, the rules their connection holds them to
// and the notices it sends them move from the organization to its
// connection, which 946 gave its id.

const (
	companyGroupsTable          = "leafen_company_groups"
	companyGroupMembersTable    = "leafen_company_group_members"
	managedUserSuspensionsTable = "leafen_managed_user_suspensions"
	managedUserPoliciesTable    = "leafen_managed_user_policies"

	nativeSSOCompanyGroupsVersion = 949
	nativeSSOCompanyGroupsName    = "native_sso_company_groups"
)

const managedUserNoticeColumns = `[[id]], [[user_id]], [[kind]], [[workspace_name]], [[status]], [[attempts]], [[next_attempt_at]], [[error_code]], [[created_at]], [[updated_at]]`

func ensureNativeSSOCompanyGroupsSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{leafen_company_groups}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[source]] TEXT NOT NULL CHECK ([[source]] IN ('scim', 'admin')),
			[[display_name]] TEXT NOT NULL CHECK (length(trim([[display_name]])) > 0),
			[[normalized_name]] TEXT NOT NULL,
			[[external_id]] TEXT NOT NULL DEFAULT '',
			[[active_generation]] INTEGER NOT NULL CHECK ([[active_generation]] >= 0),
			[[current_payload_hash]] TEXT NOT NULL DEFAULT ''
				CHECK ([[current_payload_hash]] = '' OR length([[current_payload_hash]]) = 64),
			[[deleted_at]] INTEGER NOT NULL DEFAULT 0,
			[[created_by]] TEXT NOT NULL DEFAULT '',
			[[created_at]] INTEGER NOT NULL,
			[[updated_at]] INTEGER NOT NULL
		)`,
		// A group's name is told apart by its letters as written, case and
		// all; the lowercase name orders the lists.
		`CREATE UNIQUE INDEX [[idx_leafen_company_groups_connection_name]] ON {{leafen_company_groups}} ([[connection_id]], [[display_name]])
			WHERE [[deleted_at]] = 0`,
		`CREATE INDEX [[idx_leafen_company_groups_connection_external]] ON {{leafen_company_groups}} ([[connection_id]], [[external_id]], [[id]])`,
		`CREATE TABLE {{leafen_company_group_members}} (
			[[group_id]] TEXT NOT NULL REFERENCES {{leafen_company_groups}} ([[id]]) ON DELETE CASCADE,
			[[generation]] INTEGER NOT NULL CHECK ([[generation]] > 0),
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[created_at]] INTEGER NOT NULL,
			PRIMARY KEY ([[group_id]], [[generation]], [[user_id]])
		)`,
		`CREATE INDEX [[idx_leafen_company_group_members_user]] ON {{leafen_company_group_members}} ([[user_id]], [[group_id]], [[generation]])`,
		`INSERT INTO {{leafen_company_groups}} ([[id]], [[connection_id]], [[source]], [[display_name]], [[normalized_name]], [[external_id]],
				[[active_generation]], [[current_payload_hash]], [[deleted_at]], [[created_by]], [[created_at]], [[updated_at]])
			SELECT [[id]], [[organization_id]], 'scim', [[display_name]], [[normalized_name]], [[external_id]],
				[[active_generation]], [[current_payload_hash]], [[deleted_at]], '', [[created_at]], [[updated_at]]
			FROM {{leafen_scim_groups}}`,
		`INSERT OR IGNORE INTO {{leafen_company_group_members}} ([[group_id]], [[generation]], [[user_id]], [[created_at]])
			SELECT [[link]].[[group_id]], [[link]].[[generation]], [[membership]].[[user]], [[link]].[[created_at]]
			FROM {{leafen_scim_group_members}} [[link]]
			JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[id]] = [[link]].[[organization_member_id]]`,
	}
	// Every organization's settings show the server's verified domains, and
	// a company group to the organizations whose members are on it; their
	// settings' revision moves with them.
	for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
		rows := map[string]string{"INSERT": "NEW", "UPDATE": "NEW", "DELETE": "OLD"}[event]
		statements = append(statements,
			`CREATE TRIGGER [[`+serverDomainsTable+`_settings_`+event+`]] AFTER `+event+` ON {{`+serverDomainsTable+`}}
				BEGIN UPDATE {{leafen_organization_policy_state}} SET [[settings_revision]] = [[settings_revision]] + 1; END`,
			`CREATE TRIGGER [[`+companyGroupsTable+`_settings_`+event+`]] AFTER `+event+` ON {{`+companyGroupsTable+`}}
				BEGIN UPDATE {{leafen_organization_policy_state}} SET [[settings_revision]] = [[settings_revision]] + 1
					WHERE [[organization_id]] IN (SELECT [[membership]].[[organization]] FROM {{leafen_company_group_members}} [[link]]
						JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[user]] = [[link]].[[user_id]]
						WHERE [[link]].[[group_id]] = `+rows+`.[[id]]); END`,
			`CREATE TRIGGER [[`+companyGroupMembersTable+`_settings_`+event+`]] AFTER `+event+` ON {{`+companyGroupMembersTable+`}}
				BEGIN UPDATE {{leafen_organization_policy_state}} SET [[settings_revision]] = [[settings_revision]] + 1
					WHERE [[organization_id]] IN (SELECT [[organization]] FROM {{leafen_organization_memberships}}
						WHERE [[user]] = `+rows+`.[[user_id]]); END`)
	}
	statements = append(statements,
		// Suspensions.
		`CREATE TABLE {{leafen_managed_user_suspensions}} (
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[suspended_by]] TEXT NOT NULL CHECK (length([[suspended_by]]) > 0),
			[[suspended_at]] INTEGER NOT NULL CHECK ([[suspended_at]] > 0),
			[[deletion_due_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[deletion_due_at]] >= 0),
			[[deletion_job_id]] TEXT NOT NULL DEFAULT '',
			[[kept_suspension]] INTEGER NOT NULL DEFAULT 0 CHECK ([[kept_suspension]] IN (0, 1)),
			PRIMARY KEY ([[connection_id]], [[user_id]])
		)`,
		`CREATE INDEX [[idx_leafen_managed_user_suspensions_user]] ON {{leafen_managed_user_suspensions}} ([[user_id]])`,
		`INSERT INTO {{leafen_managed_user_suspensions}} ([[connection_id]], [[user_id]], [[suspended_by]], [[suspended_at]],
				[[deletion_due_at]], [[deletion_job_id]], [[kept_suspension]])
			SELECT [[organization_id]], [[user_id]], [[suspended_by]], [[suspended_at]], [[deletion_due_at]], [[deletion_job_id]], [[kept_suspension]]
			FROM {{leafen_organization_user_suspensions}}`,
		// Rules.
		`CREATE TABLE {{leafen_managed_user_policies}} (
			[[connection_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[profile_changes]] INTEGER NOT NULL DEFAULT 1 CHECK ([[profile_changes]] IN (0, 1)),
			[[external_workspaces]] INTEGER NOT NULL DEFAULT 1 CHECK ([[external_workspaces]] IN (0, 1)),
			[[session_duration_hours]] INTEGER NOT NULL DEFAULT 4320 CHECK ([[session_duration_hours]] BETWEEN 1 AND 4320),
			[[secondary_emails]] TEXT NOT NULL DEFAULT 'disabled' CHECK ([[secondary_emails]] IN ('disabled', 'verified_domains', 'any')),
			[[updated_by]] TEXT NOT NULL DEFAULT '',
			[[updated_at]] INTEGER NOT NULL DEFAULT 0
		)`,
		`INSERT INTO {{leafen_managed_user_policies}} ([[connection_id]], [[profile_changes]], [[external_workspaces]],
				[[session_duration_hours]], [[secondary_emails]], [[updated_by]], [[updated_at]])
			SELECT [[organization_id]], [[profile_changes]], [[external_workspaces]], [[session_duration_hours]],
				[[secondary_emails]], [[updated_by]], [[updated_at]]
			FROM {{leafen_organization_managed_user_policies}}`,
		// Notices, named by the connection that sends them.
		`CREATE TABLE {{leafen_managed_user_notices_next}} (
			[[id]] TEXT PRIMARY KEY NOT NULL CHECK (length([[id]]) = 32),
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[kind]] TEXT NOT NULL CHECK ([[kind]] IN ('password_reset', 'workspace_removed')),
			[[sender_name]] TEXT NOT NULL DEFAULT '',
			[[workspace_name]] TEXT NOT NULL DEFAULT '',
			[[status]] TEXT NOT NULL CHECK ([[status]] IN ('pending', 'sent', 'skipped', 'failed')),
			[[attempts]] INTEGER NOT NULL DEFAULT 0 CHECK ([[attempts]] >= 0),
			[[next_attempt_at]] INTEGER NOT NULL CHECK ([[next_attempt_at]] >= 0),
			[[error_code]] TEXT NOT NULL DEFAULT '',
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] > 0),
			[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] > 0)
		)`,
		`INSERT INTO {{leafen_managed_user_notices_next}} ([[rowid]], [[connection_id]], [[sender_name]], `+managedUserNoticeColumns+`)
			SELECT [[rowid]], [[organization_id]], [[organization_name]], `+managedUserNoticeColumns+` FROM {{leafen_managed_user_notices}}`,
		`DROP TABLE {{leafen_managed_user_notices}}`,
		`ALTER TABLE {{leafen_managed_user_notices_next}} RENAME TO {{leafen_managed_user_notices}}`,
		`CREATE INDEX [[idx_leafen_managed_user_notices_due]] ON {{leafen_managed_user_notices}} ([[status]], [[next_attempt_at]])`,
		`CREATE INDEX [[idx_leafen_managed_user_notices_user]] ON {{leafen_managed_user_notices}} ([[user_id]])`,
		`CREATE INDEX [[idx_leafen_managed_user_notices_connection]] ON {{leafen_managed_user_notices}} ([[connection_id]])`,
		`CREATE INDEX [[idx_leafen_managed_user_notices_retention_lookup]] ON {{leafen_managed_user_notices}} ([[updated_at]], [[id]])`,
	)
	// A suspension, and a directory turning someone off or on, change who
	// may act (suspendedUserSQL in the organization module).
	for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
		for _, table := range []string{managedUserSuspensionsTable, ssoPeopleTable} {
			statements = append(statements, `CREATE TRIGGER [[leafen_access_revision_`+table+`_`+event+`]]
			AFTER `+event+` ON {{`+table+`}}
			BEGIN UPDATE {{leafen_access_revision}} SET [[revision]] = [[revision]] + 1 WHERE [[singleton]] = 'access'; END`)
		}
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	for _, table := range []string{"leafen_scim_group_members", "leafen_scim_groups", "leafen_organization_user_suspensions", "leafen_organization_managed_user_policies"} {
		if err := dropRetiredTable(app, table); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, companyGroupsTable, companyGroupMembersTable, managedUserPoliciesTable); err != nil {
		return err
	}
	return validateNativeSSOCompanyGroupsSchema(app)
}

func validateNativeSSOCompanyGroupsSchema(app core.App) error {
	for table, columns := range map[string][]string{
		companyGroupsTable:            {"id", "connection_id", "source", "display_name", "normalized_name", "external_id", "active_generation", "deleted_at"},
		companyGroupMembersTable:      {"group_id", "generation", "user_id"},
		managedUserSuspensionsTable:   {"connection_id", "user_id", "suspended_by", "suspended_at", "deletion_due_at", "deletion_job_id", "kept_suspension"},
		managedUserPoliciesTable:      {"connection_id", "profile_changes", "external_workspaces", "session_duration_hours", "secondary_emails"},
		"leafen_managed_user_notices": {"id", "connection_id", "user_id", "kind", "sender_name", "workspace_name", "status"},
	} {
		if err := requireTableColumns(app, table, columns); err != nil {
			return err
		}
	}
	for _, table := range []string{"leafen_scim_group_members", "leafen_scim_groups", "leafen_organization_user_suspensions", "leafen_organization_managed_user_policies"} {
		if err := validateRetiredTableDropped(app, table); err != nil {
			return err
		}
	}
	if app.HasTable("leafen_managed_user_notices_next") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
