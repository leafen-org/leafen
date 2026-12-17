package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// The service app passwords' table: one row a password, its service by its
// registered name, its person, and its secret kept only as its hash, as an
// app's are (app_platform_passwords.go). It goes with its person's account.
var serviceAppPasswordsSchemaSQL = []string{
	"CREATE TABLE IF NOT EXISTS `leafen_service_app_passwords` (" +
		"`id` TEXT PRIMARY KEY NOT NULL, " +
		"`service` TEXT NOT NULL, " +
		"`user_id` TEXT NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
		"`name` TEXT NOT NULL, " +
		"`secret_hash` TEXT NOT NULL UNIQUE, " +
		"`hint` TEXT NOT NULL, " +
		"`created_at` INTEGER NOT NULL, " +
		"`last_used_at` INTEGER NOT NULL DEFAULT 0)",
	"CREATE INDEX IF NOT EXISTS `idx_leafen_service_app_passwords_owner` ON `leafen_service_app_passwords` (`user_id`, `service`)",
}

func ensureNativeServiceAppPasswordsSchema(app core.App) error {
	for _, statement := range serviceAppPasswordsSchemaSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeServiceAppPasswordsSchema(app)
}

func validateNativeServiceAppPasswordsSchema(app core.App) error {
	columns, indexes := 0, 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_service_app_passwords')
		WHERE [[name]] IN ('id', 'service', 'user_id', 'name', 'secret_hash', 'hint', 'created_at', 'last_used_at')`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
		WHERE [[type]] = 'index' AND [[name]] = 'idx_leafen_service_app_passwords_owner'`).Row(&indexes); err != nil {
		return err
	}
	if columns != 8 || indexes != 1 {
		return errServiceAppPasswordsSchema
	}
	return nil
}
