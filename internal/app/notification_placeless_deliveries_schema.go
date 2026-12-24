package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The mail and pushes that wait for people's notices named a workspace each,
// a row of leafen_workspaces, and went with it as it was deleted. A notice in
// an inbox of no workspace's (ownNoticeInbox) has none, so the two tables take
// a row without one now, and still delete with their workspace those that have
// one. SQLite keeps a column's NOT NULL with its table, so each is made again,
// its rows moved as they were and its indexes as they were.

// placelessDeliveries are the two tables, with the columns each has besides
// the ones they share.
var placelessDeliveries = []struct{ table, states, due, lease, dueIndex string }{
	{table: "leafen_notification_emails", states: "'pending', 'claimed', 'sent', 'skipped', 'failed'",
		due: "`due_at` INTEGER NOT NULL CHECK (`due_at` >= 0),",
		lease: "`lease_token` TEXT NOT NULL DEFAULT '', `lease_until` INTEGER NOT NULL DEFAULT 0 CHECK (`lease_until` >= 0), " +
			"`error_code` TEXT NOT NULL DEFAULT '',",
		dueIndex: "`status`, `next_attempt_at`, `user_id`, `notification_id`"},
	{table: "leafen_web_push_deliveries", states: "'pending', 'sent', 'skipped', 'failed'",
		dueIndex: "`status`, `next_attempt_at`, `notification_id`"},
}

func ensureNativePlacelessDeliveriesSchema(app core.App) error {
	run := func(statements ...string) error {
		for _, statement := range statements {
			if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
				return err
			}
		}
		return nil
	}
	for _, each := range placelessDeliveries {
		table, next, columns, soonest := "`"+each.table+"`", "`"+each.table+"_next`", "", "0"
		if each.due != "" {
			columns, soonest = "`due_at`, `lease_token`, `lease_until`, `error_code`, ", "`due_at`"
		}
		columns = "`notification_id`, `workspace_id`, `user_id`, `status`, " + columns + "`attempts`, `next_attempt_at`, `settled_at`, `created_at`, `updated_at`"
		if err := run("CREATE TABLE "+next+" (`notification_id` TEXT PRIMARY KEY NOT NULL, "+
			"`workspace_id` TEXT REFERENCES `leafen_workspaces` (`id`) ON DELETE CASCADE, "+
			"`user_id` TEXT NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, "+
			"`status` TEXT NOT NULL CHECK (`status` IN ("+each.states+")), "+each.due+
			"`attempts` INTEGER NOT NULL DEFAULT 0 CHECK (`attempts` >= 0), "+
			"`next_attempt_at` INTEGER NOT NULL CHECK (`next_attempt_at` >= "+soonest+"), "+each.lease+
			"`settled_at` INTEGER NOT NULL DEFAULT 0 CHECK (`settled_at` >= 0), "+
			"`created_at` INTEGER NOT NULL CHECK (`created_at` >= 0), "+
			"`updated_at` INTEGER NOT NULL CHECK (`updated_at` >= `created_at`))",
			"INSERT INTO "+next+" (`rowid`, "+columns+") SELECT `rowid`, "+columns+" FROM "+table); err != nil {
			return err
		}
		kept, moved := 0, 0
		if err := app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM "+table+"), (SELECT COUNT(*) FROM (SELECT `rowid`, "+columns+" FROM "+table+
			" INTERSECT SELECT `rowid`, "+columns+" FROM "+next+"))").Row(&kept, &moved); err != nil {
			return err
		}
		if kept != moved {
			return fmt.Errorf("%s didn't move whole: %d of %d rows are the same", each.table, moved, kept)
		}
		index := func(name, columns string) string {
			return "CREATE INDEX `idx_" + each.table + "_" + name + "` ON " + table + " (" + columns + ")"
		}
		statements := []string{"DROP TABLE " + table, "ALTER TABLE " + next + " RENAME TO " + table, index("due", each.dueIndex),
			index("settled", "`settled_at`, `notification_id`"), index("workspace", "`workspace_id`, `notification_id`"), index("user_id_lookup", "`user_id`")}
		if each.lease != "" {
			statements = append(statements, index("claimed", "`status`, `lease_until`, `notification_id`"))
		}
		if err := run(statements...); err != nil {
			return err
		}
	}
	return validateNativePlacelessDeliveriesSchema(app)
}

func validateNativePlacelessDeliveriesSchema(app core.App) error {
	for _, each := range placelessDeliveries {
		held := 0
		if err := app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM pragma_table_info('" + each.table + "') WHERE `name` = 'workspace_id' AND `notnull` = 0) + " +
			"(SELECT COUNT(*) FROM pragma_foreign_key_list('" + each.table + "') WHERE `from` = 'workspace_id' AND `table` = 'leafen_workspaces' AND `on_delete` = 'CASCADE')").
			Row(&held); err != nil {
			return err
		}
		if held != 2 {
			return fmt.Errorf("%s doesn't take a row of no workspace", each.table)
		}
	}
	return nil
}
