package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 973 keeps the codes of the services' own invitations
// (service_invitations.go), and lets an account say it came in by one: the
// kinds leafen_account_joins takes are SQLite's own check, and a row of it
// named a workspace always, so that table is made again with the two kinds,
// the service in a column beside a workspace that may be none, and every row
// it held copied over where it was, its index made again, in the same
// transaction (the start keeps the data as it was before, in
// backups/migrations, schema_migration_recovery.go).

const nativeServiceInvitationsChecksum = "2669a82264a9c176e1a05c286aa2ba4ffc029bf06c5815ec600c5725b95fda69"

var serviceInvitationsSchemaSQL = []string{
	"CREATE TABLE `leafen_service_invitations` (" +
		"`token_hash` TEXT PRIMARY KEY NOT NULL CHECK (length(`token_hash`) = 43), " +
		"`token_cipher` TEXT NOT NULL CHECK (`token_cipher` <> ''), " +
		"`service` TEXT NOT NULL CHECK (length(`service`) BETWEEN 1 AND 64), " +
		"`source_id` TEXT NOT NULL CHECK (length(`source_id`) BETWEEN 1 AND 200), " +
		"`email` TEXT NOT NULL DEFAULT '' CHECK (length(`email`) <= 320 AND `email` = lower(trim(`email`))), " +
		"`inviter_id` TEXT NOT NULL CHECK (`inviter_id` <> ''), " +
		"`place` TEXT NOT NULL DEFAULT '', " +
		"`next` TEXT NOT NULL CHECK (`next` <> ''), " +
		"`mailed_item` TEXT NOT NULL DEFAULT '', " +
		"`mailed_at` INTEGER NOT NULL DEFAULT 0 CHECK (`mailed_at` >= 0), " +
		"`expires_at` INTEGER NOT NULL CHECK (`expires_at` > 0), " +
		"`created_at` INTEGER NOT NULL CHECK (`created_at` > 0), " +
		"UNIQUE (`service`, `source_id`))",
	"CREATE INDEX `idx_leafen_service_invitations_email` ON `leafen_service_invitations` (`email`, `created_at`)",
	"CREATE INDEX `idx_leafen_service_invitations_mailed` ON `leafen_service_invitations` (`inviter_id`, `mailed_at`) WHERE `mailed_at` > 0",
	"CREATE INDEX `idx_leafen_service_invitations_expires` ON `leafen_service_invitations` (`expires_at`)",
	"CREATE TABLE `leafen_account_joins_next` (" +
		"`user_id` TEXT PRIMARY KEY NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
		"`kind` TEXT NOT NULL CHECK (`kind` IN ('workspace_email', 'page_email', 'workspace_name', " +
		"'workspace_link', 'teamspace_link', 'allowed_domain', 'page_link', 'service_email', 'service_link')), " +
		"`workspace_id` TEXT REFERENCES `leafen_workspaces` (`id`) ON DELETE CASCADE, " +
		"`service` TEXT NOT NULL DEFAULT '', " +
		"`inviter_id` TEXT NOT NULL DEFAULT '', " +
		"`created_at` INTEGER NOT NULL CHECK (`created_at` > 0), " +
		"CHECK ((`service` = '') = (`workspace_id` IS NOT NULL)))",
	"INSERT INTO `leafen_account_joins_next` (`rowid`, `user_id`, `kind`, `workspace_id`, `inviter_id`, `created_at`) " +
		"SELECT `rowid`, `user_id`, `kind`, `workspace_id`, `inviter_id`, `created_at` FROM `leafen_account_joins` ORDER BY `rowid`",
	"DROP TABLE `leafen_account_joins`",
	"ALTER TABLE `leafen_account_joins_next` RENAME TO `leafen_account_joins`",
	"CREATE INDEX `idx_leafen_account_joins_workspace` ON `leafen_account_joins` (`workspace_id`)",
}

// Migration 977 lets a service's invitation say its sender lets people in
// as the owner of what it is to (account.AddressInvitation.ByOwner), whose
// mail goes at an owner's pace (invitation_mail_line.go): every invitation
// kept before it is anyone's, as their mail was.
const serviceInvitationOwnersSQL = "ALTER TABLE `leafen_service_invitations` ADD COLUMN `by_owner` INTEGER NOT NULL DEFAULT 0 CHECK (`by_owner` IN (0, 1))"

func ensureNativeServiceInvitationOwnersSchema(app core.App) error {
	if _, err := app.DB().NewQuery(serviceInvitationOwnersSQL).Execute(); err != nil {
		return err
	}
	return validateNativeServiceInvitationOwnersSchema(app)
}

func validateNativeServiceInvitationOwnersSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info('" + serviceInvitationsTable + "') " +
		"WHERE `name` = 'by_owner' AND `notnull` = 1 AND `dflt_value` = '0'").Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

func ensureNativeServiceInvitationsSchema(app core.App) error {
	for _, statement := range serviceInvitationsSchemaSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeServiceInvitationsSchema(app)
}

func validateNativeServiceInvitationsSchema(app core.App) error {
	var invitations, joins string
	var indexes int
	for table, sql := range map[string]*string{serviceInvitationsTable: &invitations, "leafen_account_joins": &joins} {
		if err := app.DB().NewQuery("SELECT COALESCE((SELECT `sql` FROM `sqlite_master` WHERE `type` = 'table' AND `name` = '" + table + "'), '')").
			Row(sql); err != nil {
			return err
		}
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM `sqlite_master` WHERE `type` = 'index' AND `name` IN " +
		"('idx_leafen_service_invitations_email', 'idx_leafen_service_invitations_mailed', 'idx_leafen_service_invitations_expires', " +
		"'idx_leafen_account_joins_workspace')").Row(&indexes); err != nil {
		return err
	}
	if !strings.Contains(invitations, "`token_hash`") || !strings.Contains(joins, "'service_email'") || !strings.Contains(joins, "`service`") || indexes != 4 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
