package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 968 lets the sign-in log keep sign-ins with an app password
// (app_password_sign_in_log.go): the ways leafen_auth_audit_events takes are
// SQLite's own check, so the table is made again with 'app_password' among
// them and three columns more — the password a sign-in went in with, and the
// service (by its registered name) or the app (by its install) it went in
// to; '' on every other row. Every row it held is copied over in the same
// transaction, and its indexes and the instance report's counting triggers
// are made again as they were (the copy fires no trigger and the drop fires
// none, so the report's count stays), with one index more: a password's
// sign-ins that went in, newest first, which the log reads to tell whether a
// sign-in comes from where the last one did. The start keeps the data as it
// was before, in backups/migrations (schema_migration_recovery.go). One that
// makes the table again after 986 makes leafen_sign_in_places_insert again
// too (sign_in_places_schema.go).

func ensureNativeAuthAuditAppPasswordSchema(app core.App) error {
	for _, statement := range []string{
		"CREATE TABLE `leafen_auth_audit_events_next` (" +
			"`id` TEXT PRIMARY KEY NOT NULL CHECK (length(`id`) = 28 AND substr(`id`, 1, 4) = 'laa_'), " +
			"`owner_id` TEXT REFERENCES `users` (`id`) ON DELETE SET NULL, " +
			"`target_email` TEXT NOT NULL DEFAULT '' CHECK (length(`target_email`) <= 254), " +
			"`method` TEXT NOT NULL CHECK (`method` IN (" +
			"'password_signup', 'password_signin', 'oauth_signin', 'mfa_totp', 'mfa_recovery', 'saml_signin', " +
			"'passkey_signin', 'device_code', 'agent_sign_in', 'invitation_join', 'setup', 'app_password')), " +
			"`phase` TEXT NOT NULL CHECK (`phase` IN ('request', 'verify')), " +
			"`outcome` TEXT NOT NULL CHECK (`outcome` IN ('success', 'failure')), " +
			"`reason_code` TEXT NOT NULL DEFAULT '' CHECK (length(`reason_code`) <= 64), " +
			"`diagnostic_reference` TEXT NOT NULL CHECK (length(`diagnostic_reference`) = 22 " +
			"AND substr(`diagnostic_reference`, 1, 3) = 'LF-' AND substr(`diagnostic_reference`, 16, 1) = '-'), " +
			"`user_agent` TEXT NOT NULL DEFAULT '' CHECK (length(`user_agent`) <= 512), " +
			"`ip` TEXT NOT NULL DEFAULT '' CHECK (length(`ip`) <= 64), " +
			"`occurred_at` INTEGER NOT NULL, " +
			"`reason_status` INTEGER NOT NULL DEFAULT 0 CHECK (`reason_status` BETWEEN 0 AND 599), " +
			"`app_password_id` TEXT NOT NULL DEFAULT '' CHECK (length(`app_password_id`) <= 64), " +
			"`app_password_service` TEXT NOT NULL DEFAULT '' CHECK (length(`app_password_service`) <= 64), " +
			"`app_password_install_id` TEXT NOT NULL DEFAULT '' CHECK (length(`app_password_install_id`) <= 64))",
		"INSERT INTO `leafen_auth_audit_events_next` (`id`, `owner_id`, `target_email`, `method`, `phase`, `outcome`, " +
			"`reason_code`, `diagnostic_reference`, `user_agent`, `ip`, `occurred_at`, `reason_status`) " +
			"SELECT `id`, `owner_id`, `target_email`, `method`, `phase`, `outcome`, `reason_code`, `diagnostic_reference`, " +
			"`user_agent`, `ip`, `occurred_at`, `reason_status` FROM `leafen_auth_audit_events`",
		"DROP TABLE `leafen_auth_audit_events`",
		"ALTER TABLE `leafen_auth_audit_events_next` RENAME TO `leafen_auth_audit_events`",
		"CREATE INDEX `leafen_auth_audit_owner_history_idx` ON `leafen_auth_audit_events` (`owner_id`, `occurred_at` DESC, `id` DESC)",
		"CREATE INDEX `leafen_auth_audit_target_history_idx` ON `leafen_auth_audit_events` (`target_email`, `occurred_at` DESC, `id` DESC)",
		"CREATE INDEX `leafen_auth_audit_time_idx` ON `leafen_auth_audit_events` (`occurred_at` DESC, `id` DESC)",
		"CREATE INDEX `leafen_auth_audit_app_password_idx` ON `leafen_auth_audit_events` (`app_password_id`, `occurred_at` DESC) " +
			"WHERE `app_password_id` != '' AND `outcome` = 'success'",
		"CREATE TRIGGER `leafen_instance_report_auth_activity_insert` AFTER INSERT ON `leafen_auth_audit_events` BEGIN " +
			"UPDATE `leafen_instance_report_authority` SET `revision` = `revision` + 1, `auth_activity_count` = `auth_activity_count` + 1, " +
			"`updated_at` = unixepoch('now') * 1000 WHERE `id` = 'current'; END",
		"CREATE TRIGGER `leafen_instance_report_auth_activity_delete` AFTER DELETE ON `leafen_auth_audit_events` BEGIN " +
			"UPDATE `leafen_instance_report_authority` SET `revision` = `revision` + 1, `auth_activity_count` = `auth_activity_count` - 1, " +
			"`updated_at` = unixepoch('now') * 1000 WHERE `id` = 'current'; END",
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAuthAuditAppPasswordSchema(app)
}

func validateNativeAuthAuditAppPasswordSchema(app core.App) error {
	var table string
	var columns, indexes int
	if err := app.DB().NewQuery("SELECT COALESCE((SELECT `sql` FROM `sqlite_master` WHERE `type` = 'table' AND `name` = 'leafen_auth_audit_events'), '')").
		Row(&table); err != nil {
		return err
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info('leafen_auth_audit_events') WHERE `name` IN " +
		"('app_password_id', 'app_password_service', 'app_password_install_id') AND `notnull` = 1").Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM `sqlite_master` WHERE `type` = 'index' AND `tbl_name` = 'leafen_auth_audit_events' " +
		"AND `name` = 'leafen_auth_audit_app_password_idx'").Row(&indexes); err != nil {
		return err
	}
	if !strings.Contains(table, "'app_password'") || columns != 3 || indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
