package smoke

import (
	"database/sql"
	"testing"
)

// undoAfterTheOffice undoes what each migration after the office's made,
// the newest first (after, by name), so each runs again over the folder as
// a server before the office left it. Foreign keys are off while it does, on
// a connection of its own, as a table taken back to an earlier form is made
// again under its name with its rows: dropping it with them on would delete
// what refers to it. A migration this test doesn't know yet stops it here,
// naming the migration to add to undoneLater.
func undoAfterTheOffice(t *testing.T, db *sql.DB, after []string) {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(t.Context(), `PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	for _, name := range after {
		undo, known := undoneAfterTheOffice[name]
		if !known {
			undo, known = undoneLater[name]
		}
		if !known {
			t.Fatalf("migration %s comes after the office's: add what undoes it to undoneLater, so it runs again", name)
		}
		for _, statement := range undo {
			if _, err := conn.ExecContext(t.Context(), statement); err != nil {
				t.Fatalf("undoing %s: %s: %v", name, statement, err)
			}
		}
	}
	if _, err := conn.ExecContext(t.Context(), `PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
}

// undoneAfterTheOffice undoes, by name, what each migration after the
// office's makes, so it runs again over a folder as a server before the
// office left it: taken back by these, a new folder's schema reads statement
// for statement as one the office's last migration left. A table made again
// is made under its own name, for a rename is refused while other tables'
// triggers name a table that isn't there: its rows go to a table beside it
// by their row ids and come back, those its earlier form refuses left out,
// and what it had on it is made again.
var undoneAfterTheOffice = map[string][]string{
	// The services' switches: the setting's column and the table of what
	// happened to accounts while a service was off.
	"native_service_switches": {
		"DROP TABLE leafen_service_account_waits",
		"ALTER TABLE leafen_server_settings DROP COLUMN services_off",
	},
	// The OIDC providers' own table, the provider of logins under way and of
	// second-factor challenges, and the server settings and the logins' states
	// as they were with one generic OIDC login.
	"native_sso_oidc_providers": {
		"DROP TABLE leafen_oidc_providers",
		"ALTER TABLE leafen_auth_provider_choices DROP COLUMN claims",
		"ALTER TABLE leafen_auth_mfa_challenges DROP COLUMN provider",
		"ALTER TABLE leafen_auth_provider_exchanges DROP COLUMN provider",
		"CREATE TABLE leafen_auth_provider_states_moving AS SELECT rowid AS moving_rowid, id, state_hash, provider, settings_revision, issuer, " +
			"nonce_hash, verifier_cipher, redirect_uri, status, expires_at, created_at, updated_at, app_return, app_challenge, " +
			"return_place FROM leafen_auth_provider_states WHERE provider IN ('google', 'oidc')",
		"DROP TABLE leafen_auth_provider_states",
		"CREATE TABLE `leafen_auth_provider_states` (\n" +
			"\t\t\t`id` TEXT PRIMARY KEY NOT NULL,\n" +
			"\t\t\t`state_hash` TEXT NOT NULL UNIQUE,\n" +
			"\t\t\t`provider` TEXT NOT NULL CHECK (`provider` IN ('google', 'oidc')),\n" +
			"\t\t\t`settings_revision` INTEGER NOT NULL,\n" +
			"\t\t\t`issuer` TEXT NOT NULL,\n" +
			"\t\t\t`nonce_hash` TEXT NOT NULL,\n" +
			"\t\t\t`verifier_cipher` TEXT NOT NULL,\n" +
			"\t\t\t`redirect_uri` TEXT NOT NULL,\n" +
			"\t\t\t`status` TEXT NOT NULL CHECK (`status` IN ('pending', 'processing', 'failed', 'consumed')),\n" +
			"\t\t\t`expires_at` INTEGER NOT NULL,\n" +
			"\t\t\t`created_at` INTEGER NOT NULL,\n" +
			"\t\t\t`updated_at` INTEGER NOT NULL\n" +
			"\t\t, `app_return` TEXT NOT NULL DEFAULT '', `app_challenge` TEXT NOT NULL DEFAULT '', `return_place` TEXT NOT NULL DEFAULT '')",
		"INSERT INTO leafen_auth_provider_states (rowid, id, state_hash, provider, settings_revision, issuer, nonce_hash, verifier_cipher, " +
			"redirect_uri, status, expires_at, created_at, updated_at, app_return, app_challenge, return_place) SELECT moving_rowid, id, state_hash, " +
			"provider, settings_revision, issuer, nonce_hash, verifier_cipher, redirect_uri, status, expires_at, created_at, updated_at, app_return, " +
			"app_challenge, return_place FROM leafen_auth_provider_states_moving",
		"DROP TABLE leafen_auth_provider_states_moving",
		"CREATE INDEX `leafen_auth_provider_states_expiry_idx`\n" +
			"\t\t\tON `leafen_auth_provider_states` (`status`, `expires_at`)",
		"CREATE INDEX `idx_leafen_auth_provider_states_secret_cipher_presence`\n" +
			"\t\t\tON `leafen_auth_provider_states` (`verifier_cipher`)\n" +
			"\t\t\tWHERE `verifier_cipher` <> ''",
		"CREATE INDEX `idx_leafen_auth_provider_states_expiry_lookup` ON `leafen_auth_provider_states` (`expires_at`)",
		"CREATE TABLE leafen_server_settings_moving AS SELECT rowid AS moving_rowid, id, format_version, revision, setup_admin_id, smtp_enabled, " +
			"smtp_host, smtp_port, smtp_username, smtp_password_cipher, smtp_tls_mode, sender_name, sender_address, require_email_verification, " +
			"google_enabled, google_client_id, google_secret_cipher, created_at, updated_at, signup_policy, member_add_policy, map_tiles_enabled, " +
			"map_tile_url, map_attribution, map_attribution_url, update_check_enabled, switcher_lists_enabled, place_search_enabled, " +
			"place_search_config_cipher, sponsor_credit_enabled, signup_contact, server_name, read_log_enabled, outward_connections_enabled, " +
			"push_relay_enabled, services_off FROM leafen_server_settings",
		"DROP TABLE leafen_server_settings",
		"CREATE TABLE `leafen_server_settings` (\n" +
			"\t\t\t`id` TEXT PRIMARY KEY NOT NULL CHECK (`id` = 'default'),\n" +
			"\t\t\t`format_version` INTEGER NOT NULL,\n" +
			"\t\t\t`revision` INTEGER NOT NULL,\n" +
			"\t\t\t`setup_admin_id` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`smtp_enabled` INTEGER NOT NULL DEFAULT 0,\n" +
			"\t\t\t`smtp_host` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`smtp_port` INTEGER NOT NULL DEFAULT 587,\n" +
			"\t\t\t`smtp_username` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`smtp_password_cipher` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`smtp_tls_mode` TEXT NOT NULL DEFAULT 'starttls',\n" +
			"\t\t\t`sender_name` TEXT NOT NULL DEFAULT 'Leafen',\n" +
			"\t\t\t`sender_address` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`require_email_verification` INTEGER NOT NULL DEFAULT 0,\n" +
			"\t\t\t`google_enabled` INTEGER NOT NULL DEFAULT 0,\n" +
			"\t\t\t`google_client_id` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`google_secret_cipher` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`oidc_enabled` INTEGER NOT NULL DEFAULT 0,\n" +
			"\t\t\t`oidc_name` TEXT NOT NULL DEFAULT 'OIDC',\n" +
			"\t\t\t`oidc_issuer` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`oidc_client_id` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`oidc_secret_cipher` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`oidc_scopes` TEXT NOT NULL DEFAULT 'openid email profile',\n" +
			"\t\t\t`created_at` INTEGER NOT NULL,\n" +
			"\t\t\t`updated_at` INTEGER NOT NULL\n" +
			"\t\t, `signup_policy` TEXT NOT NULL DEFAULT 'public'\n" +
			"\t\t\tCHECK (`signup_policy` IN ('public', 'closed')), `member_add_policy` TEXT NOT NULL DEFAULT 'enabled'\n" +
			"\t\t\tCHECK (`member_add_policy` IN ('enabled', 'disabled')), `map_tiles_enabled` INTEGER NOT NULL DEFAULT 1 CHECK (`map_tiles_enabled` IN (0, " +
			"1)), `map_tile_url` TEXT NOT NULL DEFAULT '' CHECK (length(`map_tile_url`) <= 512), " +
			"`map_attribution` TEXT NOT NULL DEFAULT '' CHECK (length(`map_attribution`) <= 200), " +
			"`map_attribution_url` TEXT NOT NULL DEFAULT '' CHECK (length(`map_attribution_url`) <= 512), " +
			"`update_check_enabled` INTEGER NOT NULL DEFAULT 1 CHECK (`update_check_enabled` IN (0, 1)), " +
			"`switcher_lists_enabled` INTEGER NOT NULL DEFAULT 1 CHECK (`switcher_lists_enabled` IN (0, 1)), " +
			"`place_search_enabled` INTEGER NOT NULL DEFAULT 0 CHECK (`place_search_enabled` IN (0,1)), " +
			"`place_search_config_cipher` TEXT NOT NULL DEFAULT '' CHECK (length(`place_search_config_cipher`)<=16384), " +
			"`sponsor_credit_enabled` INTEGER NOT NULL DEFAULT 1 CHECK (`sponsor_credit_enabled` IN (0, 1)), `signup_contact` TEXT NOT NULL DEFAULT ''\n" +
			"\t\t\tCHECK (length(`signup_contact`) <= 1200), `server_name` TEXT NOT NULL DEFAULT ''\n" +
			"\t\t\tCHECK (length(`server_name`) <= 240), `read_log_enabled` INTEGER NOT NULL DEFAULT 1 CHECK (`read_log_enabled` IN (0, 1)), " +
			"`outward_connections_enabled` INTEGER NOT NULL DEFAULT 1 CHECK (`outward_connections_enabled` IN (0, 1)), " +
			"`push_relay_enabled` INTEGER NOT NULL DEFAULT 1 CHECK (`push_relay_enabled` IN (0, 1)), `services_off` TEXT NOT NULL DEFAULT '')",
		"INSERT INTO leafen_server_settings (rowid, id, format_version, revision, setup_admin_id, smtp_enabled, smtp_host, smtp_port, smtp_username, " +
			"smtp_password_cipher, smtp_tls_mode, sender_name, sender_address, require_email_verification, google_enabled, google_client_id, " +
			"google_secret_cipher, created_at, updated_at, signup_policy, member_add_policy, map_tiles_enabled, map_tile_url, map_attribution, " +
			"map_attribution_url, update_check_enabled, switcher_lists_enabled, place_search_enabled, place_search_config_cipher, " +
			"sponsor_credit_enabled, signup_contact, server_name, read_log_enabled, outward_connections_enabled, push_relay_enabled, " +
			"services_off) SELECT moving_rowid, id, format_version, revision, setup_admin_id, smtp_enabled, smtp_host, smtp_port, smtp_username, " +
			"smtp_password_cipher, smtp_tls_mode, sender_name, sender_address, require_email_verification, google_enabled, google_client_id, " +
			"google_secret_cipher, created_at, updated_at, signup_policy, member_add_policy, map_tiles_enabled, map_tile_url, map_attribution, " +
			"map_attribution_url, update_check_enabled, switcher_lists_enabled, place_search_enabled, place_search_config_cipher, " +
			"sponsor_credit_enabled, signup_contact, server_name, read_log_enabled, outward_connections_enabled, push_relay_enabled, " +
			"services_off FROM leafen_server_settings_moving",
		"DROP TABLE leafen_server_settings_moving",
		"CREATE TRIGGER `leafen_bootstrap_authority_revision_leafen_server_settings_INSERT` AFTER INSERT ON `leafen_server_settings` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_bootstrap_authority_revision` SET revision = revision + 1 WHERE singleton = 'authority';\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_bootstrap_authority_revision_leafen_server_settings_UPDATE` AFTER UPDATE ON `leafen_server_settings` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_bootstrap_authority_revision` SET revision = revision + 1 WHERE singleton = 'authority';\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_bootstrap_authority_revision_leafen_server_settings_DELETE` AFTER DELETE ON `leafen_server_settings` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_bootstrap_authority_revision` SET revision = revision + 1 WHERE singleton = 'authority';\n" +
			"\t\t\t\tEND",
	},
	// The company groups' changes, sign-ins' group claims, the directories'
	// receipts and problems and a person's userName, and the company groups
	// and their lists made again as they were before a new source.
	"native_sso_directory_groups": {
		"DROP TABLE leafen_sso_directory_problems",
		"DROP TABLE leafen_sso_directory_receipts",
		"DROP TABLE leafen_sso_groups_claims",
		"DROP TABLE leafen_company_group_changes",
		"DROP INDEX idx_leafen_sso_people_user_name",
		"ALTER TABLE leafen_sso_people DROP COLUMN user_name",
		"CREATE TABLE leafen_company_group_members_moving AS SELECT rowid AS moving_rowid, group_id, generation, user_id, " +
			"created_at FROM leafen_company_group_members",
		"DROP TABLE leafen_company_group_members",
		"CREATE TABLE `leafen_company_group_members` (\n" +
			"\t\t\t`group_id` TEXT NOT NULL REFERENCES `leafen_company_groups` (`id`) ON DELETE CASCADE,\n" +
			"\t\t\t`generation` INTEGER NOT NULL CHECK (`generation` > 0),\n" +
			"\t\t\t`user_id` TEXT NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE,\n" +
			"\t\t\t`created_at` INTEGER NOT NULL,\n" +
			"\t\t\tPRIMARY KEY (`group_id`, `generation`, `user_id`)\n" +
			"\t\t)",
		"INSERT INTO leafen_company_group_members (rowid, group_id, generation, user_id, created_at) SELECT moving_rowid, group_id, generation, " +
			"user_id, created_at FROM leafen_company_group_members_moving",
		"DROP TABLE leafen_company_group_members_moving",
		"CREATE INDEX `idx_leafen_company_group_members_user` ON `leafen_company_group_members` (`user_id`, `group_id`, `generation`)",
		"CREATE TRIGGER `leafen_company_group_members_settings_INSERT` AFTER INSERT ON `leafen_company_group_members`\n" +
			"\t\t\t\tBEGIN UPDATE `leafen_organization_policy_state` SET `settings_revision` = `settings_revision` + 1\n" +
			"\t\t\t\t\tWHERE `organization_id` IN (SELECT `organization` FROM `leafen_organization_memberships`\n" +
			"\t\t\t\t\t\tWHERE `user` = NEW.`user_id`); END",
		"CREATE TRIGGER `leafen_company_group_members_settings_UPDATE` AFTER UPDATE ON `leafen_company_group_members`\n" +
			"\t\t\t\tBEGIN UPDATE `leafen_organization_policy_state` SET `settings_revision` = `settings_revision` + 1\n" +
			"\t\t\t\t\tWHERE `organization_id` IN (SELECT `organization` FROM `leafen_organization_memberships`\n" +
			"\t\t\t\t\t\tWHERE `user` = NEW.`user_id`); END",
		"CREATE TRIGGER `leafen_company_group_members_settings_DELETE` AFTER DELETE ON `leafen_company_group_members`\n" +
			"\t\t\t\tBEGIN UPDATE `leafen_organization_policy_state` SET `settings_revision` = `settings_revision` + 1\n" +
			"\t\t\t\t\tWHERE `organization_id` IN (SELECT `organization` FROM `leafen_organization_memberships`\n" +
			"\t\t\t\t\t\tWHERE `user` = OLD.`user_id`); END",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_company_group_members_insert` AFTER insert ON `leafen_company_group_members` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET `changed` = 1 WHERE `table_name` = 'leafen_company_group_members' AND `row_id` = NEW.rowid;\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_company_group_members_update` AFTER update ON `leafen_company_group_members` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET `changed` = 1 WHERE `table_name` = 'leafen_company_group_members' AND (`row_id` = OLD.rowid OR `row_id` = NEW.rowid);\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_company_group_members_delete` AFTER delete ON `leafen_company_group_members` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET `changed` = 1 WHERE `table_name` = 'leafen_company_group_members' AND `row_id` = OLD.rowid;\n" +
			"\t\t\t\tEND",
		"CREATE INDEX `idx_leafen_company_group_members_added`\n" +
			"\t\tON `leafen_company_group_members` (`group_id`, `generation`, `created_at`, `user_id`)",
		"CREATE TABLE leafen_company_groups_moving AS SELECT rowid AS moving_rowid, id, connection_id, source, display_name, normalized_name, " +
			"external_id, active_generation, current_payload_hash, deleted_at, created_by, created_at, " +
			"updated_at FROM leafen_company_groups WHERE source IN ('scim', 'admin')",
		"DROP TABLE leafen_company_groups",
		"CREATE TABLE `leafen_company_groups` (\n" +
			"\t\t\t`id` TEXT PRIMARY KEY NOT NULL,\n" +
			"\t\t\t`connection_id` TEXT NOT NULL REFERENCES `leafen_sso_connections` (`id`) ON DELETE CASCADE,\n" +
			"\t\t\t`source` TEXT NOT NULL CHECK (`source` IN ('scim', 'admin')),\n" +
			"\t\t\t`display_name` TEXT NOT NULL CHECK (length(trim(`display_name`)) > 0),\n" +
			"\t\t\t`normalized_name` TEXT NOT NULL,\n" +
			"\t\t\t`external_id` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`active_generation` INTEGER NOT NULL CHECK (`active_generation` >= 0),\n" +
			"\t\t\t`current_payload_hash` TEXT NOT NULL DEFAULT ''\n" +
			"\t\t\t\tCHECK (`current_payload_hash` = '' OR length(`current_payload_hash`) = 64),\n" +
			"\t\t\t`deleted_at` INTEGER NOT NULL DEFAULT 0,\n" +
			"\t\t\t`created_by` TEXT NOT NULL DEFAULT '',\n" +
			"\t\t\t`created_at` INTEGER NOT NULL,\n" +
			"\t\t\t`updated_at` INTEGER NOT NULL\n" +
			"\t\t)",
		"INSERT INTO leafen_company_groups (rowid, id, connection_id, source, display_name, normalized_name, external_id, active_generation, " +
			"current_payload_hash, deleted_at, created_by, created_at, updated_at) SELECT moving_rowid, id, connection_id, source, display_name, " +
			"normalized_name, external_id, active_generation, current_payload_hash, deleted_at, created_by, created_at, " +
			"updated_at FROM leafen_company_groups_moving",
		"DROP TABLE leafen_company_groups_moving",
		"CREATE UNIQUE INDEX `idx_leafen_company_groups_connection_name` ON `leafen_company_groups` (`connection_id`, `display_name`)\n" +
			"\t\t\tWHERE `deleted_at` = 0",
		"CREATE INDEX `idx_leafen_company_groups_connection_external` ON `leafen_company_groups` (`connection_id`, `external_id`, `id`)",
		"CREATE TRIGGER `leafen_company_groups_settings_INSERT` AFTER INSERT ON `leafen_company_groups`\n" +
			"\t\t\t\tBEGIN UPDATE `leafen_organization_policy_state` SET `settings_revision` = `settings_revision` + 1\n" +
			"\t\t\t\t\tWHERE `organization_id` IN (SELECT `membership`.`organization` FROM `leafen_company_group_members` `link`\n" +
			"\t\t\t\t\t\tJOIN `leafen_organization_memberships` `membership` ON `membership`.`user` = `link`.`user_id`\n" +
			"\t\t\t\t\t\tWHERE `link`.`group_id` = NEW.`id`); END",
		"CREATE TRIGGER `leafen_company_groups_settings_DELETE` AFTER DELETE ON `leafen_company_groups`\n" +
			"\t\t\t\tBEGIN UPDATE `leafen_organization_policy_state` SET `settings_revision` = `settings_revision` + 1\n" +
			"\t\t\t\t\tWHERE `organization_id` IN (SELECT `membership`.`organization` FROM `leafen_company_group_members` `link`\n" +
			"\t\t\t\t\t\tJOIN `leafen_organization_memberships` `membership` ON `membership`.`user` = `link`.`user_id`\n" +
			"\t\t\t\t\t\tWHERE `link`.`group_id` = OLD.`id`); END",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_company_groups_insert` AFTER insert ON `leafen_company_groups` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET `changed` = 1 WHERE `table_name` = 'leafen_company_groups' AND `row_id` = NEW.rowid;\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_company_groups_update` AFTER update ON `leafen_company_groups` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET `changed` = 1 WHERE `table_name` = 'leafen_company_groups' AND (`row_id` = OLD.rowid OR `row_id` = NEW.rowid);\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_company_groups_delete` AFTER delete ON `leafen_company_groups` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET `changed` = 1 WHERE `table_name` = 'leafen_company_groups' AND `row_id` = OLD.rowid;\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_company_groups_settings_UPDATE` AFTER UPDATE ON `leafen_company_groups`\n" +
			"\t\t\tWHEN OLD.`display_name` IS NOT NEW.`display_name` OR OLD.`deleted_at` IS NOT NEW.`deleted_at`\n" +
			"\t\t\tBEGIN UPDATE `leafen_organization_policy_state` SET `settings_revision` = `settings_revision` + 1\n" +
			"\t\t\t\tWHERE `organization_id` IN (SELECT `membership`.`organization` FROM `leafen_company_group_members` `link`\n" +
			"\t\t\t\t\tJOIN `leafen_organization_memberships` `membership` ON `membership`.`user` = `link`.`user_id`\n" +
			"\t\t\t\t\tWHERE `link`.`group_id` = NEW.`id` AND `link`.`generation` = OLD.`active_generation`); END",
	},
	// The organizations' administrator groups and the triggers that tell a
	// company group is in use; its four list triggers are gone already where
	// a later migration made them again.
	"native_company_groups_in_use": {
		"DROP TRIGGER IF EXISTS leafen_company_group_member_in_use_insert",
		"DROP TRIGGER IF EXISTS leafen_company_group_member_in_use_delete",
		"DROP TRIGGER IF EXISTS leafen_company_group_member_in_use_update",
		"DROP TRIGGER IF EXISTS leafen_company_group_in_use_update",
		"DROP TRIGGER leafen_company_group_admin_gone",
		"DROP TABLE leafen_organization_admin_groups",
	},
	// A conversion's cells' spans.
	"native_property_conversion_cell_spans": {
		"ALTER TABLE leafen_database_property_conversion_cells DROP COLUMN spans",
	},
	// It changes only rows: nothing to undo.
	"native_search_linked_database_names": nil,
	// An account's start screen.
	"native_account_start_screen": {
		"ALTER TABLE leafen_account_display_preferences DROP COLUMN start_screen",
	},
	// The credit access assignments made again with a key on their group
	// alone, as before company groups could be given credit access.
	"native_credit_access_company_groups": {
		"DROP TRIGGER leafen_credit_access_group_gone",
		"DROP TRIGGER leafen_credit_access_company_group_delete",
		"DROP TRIGGER leafen_credit_access_company_group_gone",
		"CREATE TABLE leafen_notion_credit_access_assignments_moving AS SELECT rowid AS moving_rowid, id, workspace_id, policy_id, selector_type, " +
			"user_id, group_id, scim_attribute, scim_value, version, created_at, updated_at FROM leafen_notion_credit_access_assignments",
		"DROP TABLE leafen_notion_credit_access_assignments",
		"CREATE TABLE `leafen_notion_credit_access_assignments` (\n" +
			"\t\t\t`id` TEXT PRIMARY KEY NOT NULL CHECK (length(`id`) = 15),\n" +
			"\t\t\t`workspace_id` TEXT NOT NULL,\n" +
			"\t\t\t`policy_id` TEXT NOT NULL,\n" +
			"\t\t\t`selector_type` TEXT NOT NULL CHECK (`selector_type` IN\n" +
			"\t\t\t\t('all_space_members', 'user', 'space_permission_group', 'scim_attribute')),\n" +
			"\t\t\t`user_id` TEXT,\n" +
			"\t\t\t`group_id` TEXT,\n" +
			"\t\t\t`scim_attribute` TEXT CHECK (`scim_attribute` IS NULL OR `scim_attribute` IN\n" +
			"\t\t\t\t('cost_center', 'department', 'division', 'user_type')),\n" +
			"\t\t\t`scim_value` TEXT CHECK (`scim_value` IS NULL OR length(`scim_value`) BETWEEN 1 AND 1024),\n" +
			"\t\t\t`version` INTEGER NOT NULL CHECK (`version` >= 1),\n" +
			"\t\t\t`created_at` INTEGER NOT NULL CHECK (`created_at` >= 0),\n" +
			"\t\t\t`updated_at` INTEGER NOT NULL CHECK (`updated_at` >= `created_at`),\n" +
			"\t\t\tCHECK ((`selector_type` = 'all_space_members' AND `user_id` IS NULL AND `group_id` IS NULL\n" +
			"\t\t\t\t\tAND `scim_attribute` IS NULL AND `scim_value` IS NULL) OR\n" +
			"\t\t\t\t(`selector_type` = 'user' AND length(`user_id`) = 15 AND `group_id` IS NULL\n" +
			"\t\t\t\t\tAND `scim_attribute` IS NULL AND `scim_value` IS NULL) OR\n" +
			"\t\t\t\t(`selector_type` = 'space_permission_group' AND length(`group_id`) = 15 AND `user_id` IS NULL\n" +
			"\t\t\t\t\tAND `scim_attribute` IS NULL AND `scim_value` IS NULL) OR\n" +
			"\t\t\t\t(`selector_type` = 'scim_attribute' AND `scim_attribute` IS NOT NULL AND `scim_value` IS NOT NULL\n" +
			"\t\t\t\t\tAND `user_id` IS NULL AND `group_id` IS NULL)),\n" +
			"\t\t\tFOREIGN KEY (`workspace_id`) REFERENCES `leafen_workspaces` (`id`) ON DELETE CASCADE,\n" +
			"\t\t\tFOREIGN KEY (`policy_id`) REFERENCES `leafen_notion_credit_access_policies` (`id`) ON DELETE CASCADE,\n" +
			"\t\t\tFOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE,\n" +
			"\t\t\tFOREIGN KEY (`group_id`) REFERENCES `leafen_workspace_permission_groups` (`id`) ON DELETE CASCADE\n" +
			"\t\t)",
		"INSERT INTO leafen_notion_credit_access_assignments (rowid, id, workspace_id, policy_id, selector_type, user_id, group_id, scim_attribute, " +
			"scim_value, version, created_at, updated_at) SELECT moving_rowid, id, workspace_id, policy_id, selector_type, user_id, group_id, " +
			"scim_attribute, scim_value, version, created_at, updated_at FROM leafen_notion_credit_access_assignments_moving",
		"DROP TABLE leafen_notion_credit_access_assignments_moving",
		"CREATE UNIQUE INDEX `idx_leafen_credit_access_assignment_selector`\n" +
			"\t\t\tON `leafen_notion_credit_access_assignments` (`workspace_id`, `selector_type`,\n" +
			"\t\t\t\tifnull(`user_id`, ''), ifnull(`group_id`, ''), ifnull(`scim_attribute`, ''), ifnull(`scim_value`, ''))",
		"CREATE INDEX `idx_leafen_credit_access_assignment_policy`\n" +
			"\t\t\tON `leafen_notion_credit_access_assignments` (`policy_id`, `id`)",
		"CREATE INDEX `idx_leafen_credit_access_assignment_user`\n" +
			"\t\t\tON `leafen_notion_credit_access_assignments` (`user_id`, `workspace_id`)",
		"CREATE INDEX `idx_leafen_credit_access_assignment_group`\n" +
			"\t\t\tON `leafen_notion_credit_access_assignments` (`group_id`)",
		"CREATE TRIGGER `leafen_credit_access_assignment_insert` AFTER INSERT ON `leafen_notion_credit_access_assignments` BEGIN\n" +
			"\t\t\tUPDATE `leafen_notion_credit_access_revisions` SET `revision` = `revision` + 1\n" +
			"\t\t\tWHERE `workspace_id` = NEW.`workspace_id`;\n" +
			"\t\tEND",
		"CREATE TRIGGER `leafen_credit_access_assignment_update` AFTER UPDATE ON `leafen_notion_credit_access_assignments` BEGIN\n" +
			"\t\t\tUPDATE `leafen_notion_credit_access_revisions` SET `revision` = `revision` + 1\n" +
			"\t\t\tWHERE `workspace_id` = OLD.`workspace_id`;\n" +
			"\t\tEND",
		"CREATE TRIGGER `leafen_credit_access_assignment_delete` AFTER DELETE ON `leafen_notion_credit_access_assignments` BEGIN\n" +
			"\t\t\tUPDATE `leafen_notion_credit_access_revisions` SET `revision` = `revision` + 1\n" +
			"\t\t\tWHERE `workspace_id` = OLD.`workspace_id`;\n" +
			"\t\tEND",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_notion_credit_access_assignments_insert` AFTER insert ON `leafen_notion_credit_access_assignments` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET changed = 1 WHERE table_name = 'leafen_notion_credit_access_assignments' AND `row_id` = NEW.rowid;\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_notion_credit_access_assignments_update` AFTER update ON `leafen_notion_credit_access_assignments` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET changed = 1 WHERE table_name = 'leafen_notion_credit_access_assignments' AND (`row_id` = OLD.rowid OR `row_id` = NEW.rowid);\n" +
			"\t\t\t\tEND",
		"CREATE TRIGGER `leafen_instance_product_export_revision_leafen_notion_credit_access_assignments_delete` AFTER delete ON `leafen_notion_credit_access_assignments` BEGIN\n" +
			"\t\t\t\t\tUPDATE `leafen_instance_product_export_source_revisions`\n" +
			"\t\t\t\t\tSET changed = 1 WHERE table_name = 'leafen_notion_credit_access_assignments' AND `row_id` = OLD.rowid;\n" +
			"\t\t\t\tEND",
	},
	// The pages still drafts.
	"native_page_drafts": {
		"DROP TABLE leafen_page_drafts",
	},
	// The page indexes a draft's leaving reads its holdings by.
	"native_page_draft_holdings_index": {
		"DROP INDEX idx_leafen_file_uploads_page",
		"DROP INDEX idx_leafen_page_invite_emails_page",
		"DROP INDEX idx_leafen_view_links_page",
		"DROP INDEX idx_leafen_app_data_page",
		"DROP INDEX idx_leafen_app_person_data_page",
	},
	// The sign-in each draft has been open on.
	"native_page_draft_opened_in": {
		"ALTER TABLE leafen_page_drafts DROP COLUMN opened_in",
	},
	// The company groups' list triggers made again to look from their people's
	// workspaces: the earlier ones come back as their own migration runs again.
	"native_company_group_places_by_people": {
		"DROP TRIGGER leafen_company_group_member_in_use_insert",
		"DROP TRIGGER leafen_company_group_member_in_use_delete",
		"DROP TRIGGER leafen_company_group_member_in_use_update",
		"DROP TRIGGER leafen_company_group_in_use_update",
	},
	// The text cells that mention something, by their database and property.
	"native_database_row_mention_cells_index": {
		"DROP INDEX idx_leafen_database_row_values_mentions",
	},
	// Each app's waiting events in the order their turns come.
	"native_platform_app_events_app_turn": {
		"DROP INDEX idx_leafen_platform_app_events_app_turn",
	},
	// The number the services' accounts are read by, and what moves it.
	"native_service_accounts_version": {
		"DROP TRIGGER leafen_service_accounts_version_profile_state_insert",
		"DROP TRIGGER leafen_service_accounts_version_profile_state_update",
		"DROP TRIGGER leafen_service_accounts_version_profile_state_delete",
		"DROP TRIGGER leafen_service_accounts_version_sso_people_insert",
		"DROP TRIGGER leafen_service_accounts_version_sso_people_update",
		"DROP TRIGGER leafen_service_accounts_version_sso_people_delete",
		"DROP TRIGGER leafen_service_accounts_version_company_groups_insert",
		"DROP TRIGGER leafen_service_accounts_version_company_groups_update",
		"DROP TRIGGER leafen_service_accounts_version_company_groups_delete",
		"DROP TRIGGER leafen_service_accounts_version_company_group_members_insert",
		"DROP TRIGGER leafen_service_accounts_version_company_group_members_update",
		"DROP TRIGGER leafen_service_accounts_version_company_group_members_delete",
		"DROP TRIGGER leafen_service_accounts_version_managed_suspensions_insert",
		"DROP TRIGGER leafen_service_accounts_version_managed_suspensions_update",
		"DROP TRIGGER leafen_service_accounts_version_managed_suspensions_delete",
		"DROP TRIGGER leafen_service_accounts_version_connection_administrators_insert",
		"DROP TRIGGER leafen_service_accounts_version_connection_administrators_update",
		"DROP TRIGGER leafen_service_accounts_version_connection_administrators_delete",
		"DROP TRIGGER leafen_service_accounts_version_account_emails_insert",
		"DROP TRIGGER leafen_service_accounts_version_account_emails_update",
		"DROP TRIGGER leafen_service_accounts_version_account_emails_delete",
		"DROP TRIGGER leafen_service_accounts_version_unproven_emails_insert",
		"DROP TRIGGER leafen_service_accounts_version_unproven_emails_update",
		"DROP TRIGGER leafen_service_accounts_version_unproven_emails_delete",
		"DROP TRIGGER leafen_service_accounts_version_workspace_memberships_insert",
		"DROP TRIGGER leafen_service_accounts_version_workspace_memberships_update",
		"DROP TRIGGER leafen_service_accounts_version_workspace_memberships_delete",
		"DROP TRIGGER leafen_service_accounts_version_organization_memberships_insert",
		"DROP TRIGGER leafen_service_accounts_version_organization_memberships_update",
		"DROP TRIGGER leafen_service_accounts_version_organization_memberships_delete",
		"DROP TRIGGER leafen_service_accounts_version_server_domains_insert",
		"DROP TRIGGER leafen_service_accounts_version_server_domains_update",
		"DROP TRIGGER leafen_service_accounts_version_server_domains_delete",
		"DROP TABLE leafen_service_accounts_version",
	},
	// Whether a connection's OIDC login is reached on the server's network.
	"native_oidc_provider_server_network": {
		"ALTER TABLE leafen_oidc_providers DROP COLUMN server_network",
	},
	// The documents' index over the embeds too, and the one over file and PDF
	// blocks it took the place of.
	"native_workspace_document_holders": {
		"DROP INDEX idx_leafen_blocks_workspace_document_holders",
		"CREATE INDEX `idx_leafen_blocks_workspace_documents`\n\t\t\tON `leafen_blocks` (`workspace_id`, `updated`, `id`) WHERE `type` IN ('file', 'pdf')",
	},
	// Every database item's title by its words, kept by its database.
	"native_database_row_title_index": {
		"DROP INDEX idx_leafen_database_row_values_title_words",
	},
	// The relation property's trigger made again to read its relation cells
	// alone as it turns two-way or one-way: the one before is made again as
	// its migration, from before the office's, left it.
	"native_relation_backlinks_two_way": {
		"DROP TRIGGER leafen_page_backlinks_relation_property",
		relationPropertyBacklinksAsLinksRead,
	},
	// It changes only rows of the search index's queue: nothing to undo.
	"native_search_file_names_shown": nil,
	// It mends only the title spans pages and their history kept: nothing
	// to undo.
	"native_page_title_spans_mended": nil,
	// A file catalog's packages kept in parts.
	"native_app_catalog_package_parts": {
		"DROP TABLE leafen_app_catalog_package_parts",
	},
	// It gives only rows that came in a file or a move the time they were
	// made: nothing to undo.
	"native_database_row_made_times_mended": nil,
	// Where the reading of the versions kept before for the files they name
	// got to, and what versions let go of waiting for its cleanup.
	"native_page_history_naming": {
		"DROP TRIGGER leafen_page_history_named_files_DELETE",
		"DROP TABLE leafen_page_history_naming",
	},
	// How long the name of the block a page hangs on may be: no page's own
	// value changed with it.
	"native_page_anchor_block_length": {
		`UPDATE _collections SET fields = replace(fields, '"max":4096,"min":0,"name":"anchor_block_id"', '"max":64,"min":0,"name":"anchor_block_id"') ` +
			`WHERE name = 'leafen_pages'`,
	},
	// A deleted database's views of other databases' sources.
	"native_deleted_database_linked_views": {
		"ALTER TABLE leafen_deleted_databases DROP COLUMN linked_views",
	},
	// The references of views', properties' and buttons' files going and moving
	// with them. The references it makes stay: a server before reads none of
	// their kinds.
	"native_settings_file_references": {
		"DROP TRIGGER leafen_database_settings_files_DELETE",
		"DROP TRIGGER leafen_database_views_files_DELETE",
		"DROP TRIGGER leafen_database_views_files_UPDATE",
		"DROP TRIGGER leafen_database_properties_files_DELETE",
		"DROP TRIGGER leafen_database_properties_files_UPDATE",
	},
}
