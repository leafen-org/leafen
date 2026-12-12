package app

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 948: a SCIM directory belongs to an SSO connection. Its settings, tokens,
// group operations and the index its lists are read by are made again keyed
// by the connection, which 946 gave each organization's id, so a token an
// identity provider holds keeps working. The people a directory sent are the
// connection's (leafen_sso_people), each under the id of the membership it
// made — the id the identity provider was given and still uses — with its
// external id and whether it is active; the membership stays as the
// organization's own record of a member the directory manages. An operation
// on a group's members still under way names them by account from now on;
// one naming a member gone since is ended as failed.

const (
	ssoPeopleTable = "leafen_sso_people"

	nativeSSOSCIMDirectoriesVersion = 948
	nativeSSOSCIMDirectoriesName    = "native_sso_scim_directories"

	scimListAccessPersonGoneTrigger = "leafen_scim_list_access_person_gone"
)

const (
	scimSettingsColumns  = `[[enabled]], [[provisioning_mode]], [[deprovision_action]], [[revision]], [[updated_by]], [[created_at]], [[updated_at]]`
	scimTokenColumns     = `[[id]], [[label]], [[token_prefix]], [[token_hash]], [[status]], [[expires_at]], [[last_used_at]], [[created_by]], [[created_at]], [[revoked_at]]`
	scimOperationColumns = `[[id]], [[kind]], [[resource_id]], [[payload_hash]], [[payload_json]], [[target_generation]],
		[[cursor]], [[total]], [[status]], [[terminal_at]], [[created_at]], [[updated_at]], [[phase]], [[recovery_phase]], [[next_attempt_at]]`
	scimListAccessStateColumns = `[[list_id]], [[resource_type]], [[filter_key]], [[filter_value]], [[total]]`
	scimListAccessEntryColumns = `[[list_id]], [[resource_id]]`
	scimListAccessTreeColumns  = `[[list_id]], [[prefix]], [[parent_prefix]], [[active_count]], [[terminal_count]]`
)

func ensureNativeSSOSCIMDirectoriesSchema(app core.App) error {
	now := time.Now().UTC().UnixMilli()
	statements := []string{
		`CREATE TABLE {{leafen_sso_people}} (
			[[id]] TEXT PRIMARY KEY NOT NULL CHECK (length([[id]]) BETWEEN 1 AND 64),
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[external_id]] TEXT NOT NULL DEFAULT '',
			[[active]] INTEGER NOT NULL CHECK ([[active]] IN (0, 1)),
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
			[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] >= 0),
			UNIQUE ([[connection_id]], [[user_id]])
		)`,
		`CREATE UNIQUE INDEX [[idx_leafen_sso_people_external]] ON {{leafen_sso_people}} ([[connection_id]], [[external_id]])
			WHERE [[external_id]] != ''`,
		`CREATE INDEX [[idx_leafen_sso_people_user]] ON {{leafen_sso_people}} ([[user_id]], [[connection_id]])`,
		`INSERT INTO {{leafen_sso_people}} ([[id]], [[connection_id]], [[user_id]], [[external_id]], [[active]], [[created_at]], [[updated_at]])
			SELECT [[id]], [[organization]], [[user]], [[scim_external_id]], [[status]] = 'active', ` + strconv.FormatInt(now, 10) + `, ` + strconv.FormatInt(now, 10) + `
			FROM {{leafen_organization_memberships}} WHERE [[scim_managed]] = 1`,
		`UPDATE {{leafen_organization_memberships}} SET [[scim_external_id]] = '' WHERE [[scim_external_id]] != ''`,
		// The deleted memberships' trigger goes: the lists name people now.
		`DROP TRIGGER IF EXISTS {{` + scimListAccessMembershipGoneTrigger + `}}`,
	}
	// Set aside the dependents of the tables made again.
	for _, moving := range []struct{ table, columns string }{
		{"leafen_scim_operation_members", `[[operation_id]], [[position]], [[organization_member_id]], [[created_at]]`},
		{"leafen_scim_list_access_entries", scimListAccessEntryColumns},
		{"leafen_scim_list_access_tree", scimListAccessTreeColumns},
	} {
		statements = append(statements,
			`CREATE TABLE {{`+moving.table+`_moving}} AS SELECT [[rowid]] AS [[moving_rowid]], `+moving.columns+` FROM {{`+moving.table+`}}`,
			`DROP TABLE {{`+moving.table+`}}`)
	}
	statements = append(statements,
		// Settings.
		`CREATE TABLE {{leafen_scim_settings_next}} (
			[[connection_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[enabled]] INTEGER NOT NULL CHECK ([[enabled]] IN (0, 1)),
			[[provisioning_mode]] TEXT NOT NULL CHECK ([[provisioning_mode]] = 'scim_v2'),
			[[deprovision_action]] TEXT NOT NULL CHECK ([[deprovision_action]] = 'deactivate'),
			[[revision]] INTEGER NOT NULL CHECK ([[revision]] > 0),
			[[updated_by]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE RESTRICT,
			[[created_at]] INTEGER NOT NULL,
			[[updated_at]] INTEGER NOT NULL
		)`,
		`INSERT INTO {{leafen_scim_settings_next}} ([[rowid]], [[connection_id]], `+scimSettingsColumns+`)
			SELECT [[rowid]], [[organization_id]], `+scimSettingsColumns+` FROM {{leafen_scim_settings}}`,
		`DROP TABLE {{leafen_scim_settings}}`,
		`ALTER TABLE {{leafen_scim_settings_next}} RENAME TO {{leafen_scim_settings}}`,
		`CREATE INDEX [[idx_leafen_scim_settings_updated_by_lookup]] ON {{leafen_scim_settings}} ([[updated_by]])`,
		// Tokens.
		`CREATE TABLE {{leafen_scim_tokens_next}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[label]] TEXT NOT NULL,
			[[token_prefix]] TEXT NOT NULL UNIQUE,
			[[token_hash]] TEXT NOT NULL CHECK (length([[token_hash]]) = 64),
			[[status]] TEXT NOT NULL CHECK ([[status]] IN ('active', 'revoked')),
			[[expires_at]] INTEGER NOT NULL DEFAULT 0,
			[[last_used_at]] INTEGER NOT NULL DEFAULT 0,
			[[created_by]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE RESTRICT,
			[[created_at]] INTEGER NOT NULL,
			[[revoked_at]] INTEGER NOT NULL DEFAULT 0
		)`,
		`INSERT INTO {{leafen_scim_tokens_next}} ([[rowid]], [[connection_id]], `+scimTokenColumns+`)
			SELECT [[rowid]], [[organization_id]], `+scimTokenColumns+` FROM {{leafen_scim_tokens}}`,
		`DROP TABLE {{leafen_scim_tokens}}`,
		`ALTER TABLE {{leafen_scim_tokens_next}} RENAME TO {{leafen_scim_tokens}}`,
		`CREATE INDEX [[idx_leafen_scim_tokens_connection_created]] ON {{leafen_scim_tokens}} ([[connection_id]], [[created_at]], [[id]])`,
		`CREATE INDEX [[idx_leafen_scim_tokens_created_by_lookup]] ON {{leafen_scim_tokens}} ([[created_by]])`,
		// Operations and their members, by account.
		`CREATE TABLE {{leafen_scim_operations_next}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[kind]] TEXT NOT NULL CHECK ([[kind]] IN ('group_replace', 'group_delete')),
			[[resource_id]] TEXT NOT NULL,
			[[payload_hash]] TEXT NOT NULL CHECK (length([[payload_hash]]) = 64),
			[[payload_json]] TEXT NOT NULL,
			[[target_generation]] INTEGER NOT NULL CHECK ([[target_generation]] >= 0),
			[[cursor]] INTEGER NOT NULL CHECK ([[cursor]] >= 0),
			[[total]] INTEGER NOT NULL CHECK ([[total]] >= 0),
			[[status]] TEXT NOT NULL CHECK ([[status]] IN ('pending', 'completed', 'failed')),
			[[terminal_at]] INTEGER NOT NULL DEFAULT 0,
			[[created_at]] INTEGER NOT NULL,
			[[updated_at]] INTEGER NOT NULL,
			[[phase]] TEXT NOT NULL DEFAULT 'apply' CHECK ([[phase]] IN ('apply', 'cleanup')),
			[[recovery_phase]] TEXT NOT NULL DEFAULT '' CHECK ([[recovery_phase]] IN ('', 'discard')),
			[[next_attempt_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[next_attempt_at]] >= 0)
		)`,
		`INSERT INTO {{leafen_scim_operations_next}} ([[rowid]], [[connection_id]], `+scimOperationColumns+`)
			SELECT [[rowid]], [[organization_id]], `+scimOperationColumns+` FROM {{leafen_scim_operations}}`,
		`DROP TABLE {{leafen_scim_operations}}`,
		`ALTER TABLE {{leafen_scim_operations_next}} RENAME TO {{leafen_scim_operations}}`,
		`CREATE UNIQUE INDEX [[leafen_scim_operations_pending_resource_idx]] ON {{leafen_scim_operations}} ([[connection_id]], [[kind]], [[resource_id]])
			WHERE [[status]] = 'pending'`,
		`CREATE INDEX [[leafen_scim_operations_pending_idx]] ON {{leafen_scim_operations}} (
			[[status]], [[next_attempt_at]], [[updated_at]], [[created_at]], [[id]]) WHERE [[status]] = 'pending'`,
		`CREATE INDEX [[idx_leafen_scim_operations_connection_lookup]] ON {{leafen_scim_operations}} ([[connection_id]])`,
		`CREATE TABLE {{leafen_scim_operation_members}} (
			[[operation_id]] TEXT NOT NULL REFERENCES {{leafen_scim_operations}} ([[id]]) ON DELETE CASCADE,
			[[position]] INTEGER NOT NULL CHECK ([[position]] >= 0),
			[[user_id]] TEXT NOT NULL,
			[[created_at]] INTEGER NOT NULL,
			PRIMARY KEY ([[operation_id]], [[position]]),
			UNIQUE ([[operation_id]], [[user_id]])
		)`,
		`CREATE INDEX [[idx_leafen_scim_operation_members_user]] ON {{leafen_scim_operation_members}} ([[user_id]])`,
		// A pending operation naming a member gone since ends as failed.
		`UPDATE {{leafen_scim_operations}} SET [[status]] = 'failed', [[terminal_at]] = `+strconv.FormatInt(now, 10)+`, [[updated_at]] = `+strconv.FormatInt(now, 10)+`
			WHERE [[status]] = 'pending' AND [[id]] IN (
				SELECT [[moving]].[[operation_id]] FROM {{leafen_scim_operation_members_moving}} [[moving]]
				LEFT JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[id]] = [[moving]].[[organization_member_id]]
				WHERE [[membership]].[[id]] IS NULL)`,
		`INSERT INTO {{leafen_scim_operation_members}} ([[rowid]], [[operation_id]], [[position]], [[user_id]], [[created_at]])
			SELECT [[moving]].[[moving_rowid]], [[moving]].[[operation_id]], [[moving]].[[position]], [[membership]].[[user]], [[moving]].[[created_at]]
			FROM {{leafen_scim_operation_members_moving}} [[moving]]
			JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[id]] = [[moving]].[[organization_member_id]]`,
		`DROP TABLE {{leafen_scim_operation_members_moving}}`,
		// The lists' index.
		`CREATE TABLE {{leafen_scim_list_access_state_next}} (
			[[list_id]] INTEGER PRIMARY KEY AUTOINCREMENT,
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[resource_type]] TEXT NOT NULL CHECK ([[resource_type]] IN ('user', 'group')),
			[[filter_key]] TEXT NOT NULL,
			[[filter_value]] TEXT NOT NULL,
			[[total]] INTEGER NOT NULL CHECK ([[total]] >= 0),
			UNIQUE ([[connection_id]], [[resource_type]], [[filter_key]])
		)`,
		`INSERT INTO {{leafen_scim_list_access_state_next}} ([[connection_id]], `+scimListAccessStateColumns+`)
			SELECT [[organization_id]], `+scimListAccessStateColumns+` FROM {{leafen_scim_list_access_state}}`,
		`DROP TABLE {{leafen_scim_list_access_state}}`,
		`ALTER TABLE {{leafen_scim_list_access_state_next}} RENAME TO {{leafen_scim_list_access_state}}`,
		`CREATE TABLE {{leafen_scim_list_access_entries}} (
			[[list_id]] INTEGER NOT NULL REFERENCES {{leafen_scim_list_access_state}} ([[list_id]]) ON DELETE CASCADE,
			[[resource_id]] TEXT NOT NULL CHECK ([[resource_id]] != ''),
			PRIMARY KEY ([[list_id]], [[resource_id]])
		)`,
		`INSERT INTO {{leafen_scim_list_access_entries}} ([[rowid]], `+scimListAccessEntryColumns+`)
			SELECT [[moving_rowid]], `+scimListAccessEntryColumns+` FROM {{leafen_scim_list_access_entries_moving}}`,
		`DROP TABLE {{leafen_scim_list_access_entries_moving}}`,
		`CREATE TABLE {{leafen_scim_list_access_tree}} (
			[[list_id]] INTEGER NOT NULL REFERENCES {{leafen_scim_list_access_state}} ([[list_id]]) ON DELETE CASCADE,
			[[prefix]] TEXT NOT NULL CHECK ([[prefix]] != ''),
			[[parent_prefix]] TEXT NOT NULL,
			[[active_count]] INTEGER NOT NULL CHECK ([[active_count]] >= 0),
			[[terminal_count]] INTEGER NOT NULL CHECK ([[terminal_count]] IN (0, 1) AND [[terminal_count]] <= [[active_count]]),
			PRIMARY KEY ([[list_id]], [[prefix]])
		)`,
		`INSERT INTO {{leafen_scim_list_access_tree}} ([[rowid]], `+scimListAccessTreeColumns+`)
			SELECT [[moving_rowid]], `+scimListAccessTreeColumns+` FROM {{leafen_scim_list_access_tree_moving}}`,
		`DROP TABLE {{leafen_scim_list_access_tree_moving}}`,
		`CREATE INDEX [[idx_leafen_scim_list_access_tree_parent]] ON {{leafen_scim_list_access_tree}} (
			[[list_id]], [[parent_prefix]], [[prefix]], [[active_count]])`,
	)
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	// A person gone by any path leaves the connection's user lists.
	leave := scimListAccessLeaveStatements("OLD.[[id]]", scimListAccessConnectionUserLists("OLD.[[connection_id]]"))
	if _, err := app.DB().NewQuery(`CREATE TRIGGER {{` + scimListAccessPersonGoneTrigger + `}}
		AFTER DELETE ON {{leafen_sso_people}}
		BEGIN ` + strings.Join(leave, "; ") + `; END`).Execute(); err != nil {
		return err
	}
	if err := trackInstanceProductExportSourceRevisions(app, ssoPeopleTable, "leafen_scim_settings",
		"leafen_scim_list_access_state", "leafen_scim_list_access_entries", "leafen_scim_list_access_tree"); err != nil {
		return err
	}
	return validateNativeSSOSCIMDirectoriesSchema(app)
}

// scimListAccessConnectionUserLists is the SQL of a connection's SCIM user
// lists, the connection named by the given expression.
func scimListAccessConnectionUserLists(connection string) string {
	return `SELECT [[list_id]] FROM {{leafen_scim_list_access_state}}
		WHERE [[connection_id]] = ` + connection + ` AND [[resource_type]] = 'user'`
}

func validateNativeSSOSCIMDirectoriesSchema(app core.App) error {
	for table, columns := range map[string][]string{
		ssoPeopleTable:                    {"id", "connection_id", "user_id", "external_id", "active"},
		"leafen_scim_settings":            {"connection_id", "enabled", "revision"},
		"leafen_scim_tokens":              {"id", "connection_id", "token_prefix", "token_hash"},
		"leafen_scim_operations":          {"id", "connection_id", "kind", "resource_id"},
		"leafen_scim_operation_members":   {"operation_id", "position", "user_id"},
		"leafen_scim_list_access_state":   {"list_id", "connection_id", "resource_type", "filter_key"},
		"leafen_scim_list_access_entries": {"list_id", "resource_id"},
		"leafen_scim_list_access_tree":    {"list_id", "prefix", "parent_prefix"},
	} {
		if err := requireTableColumns(app, table, columns); err != nil {
			return err
		}
	}
	var found, left int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = '`+scimListAccessPersonGoneTrigger+`'),
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[name]] LIKE '%\_moving' ESCAPE '\' AND [[name]] LIKE 'leafen\_scim\_%' ESCAPE '\')`).
		Row(&found, &left); err != nil {
		return err
	}
	if found != 1 || left != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
