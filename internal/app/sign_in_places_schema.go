package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 986 keeps where each person signs in from as they sign in: one
// row a person, program (user agent), address and way in — an app password or
// not, the app's window or a browser's —, with the first and the last of those
// sign-ins and how many there were. A service reads a person's sign-ins so
// (serviceSignIns); it grouped the whole log for that at every page, seconds a
// page where the log held a million sign-ins.
//
// leafen_sign_in_places_insert counts each line the log takes
// (recordAuthAttemptInTransaction, and a server reset's carrying the owner's
// lines over) in the line's own write, so the two never disagree. The log's
// lines are only ever added: nothing changes one or takes one out, deleting an
// account included, which keeps the person's lines (accountDeletionInventory)
// and so these rows with them. Only a users record that goes takes its rows
// away, and its lines stay in the log without their person. A change that
// edits or retires lines of the log does the same to their rows here, or an
// address would stay here after it left the log. One that makes the log's
// table again makes this trigger again; the check below finds it missing
// otherwise.
//
// The primary key finds a person's rows, and a page sorts those: an index by
// last_at would read past everyone else's for a few people's page.

const (
	signInPlacesTable   = "leafen_sign_in_places"
	signInPlacesTrigger = "leafen_sign_in_places_insert"
)

var signInPlacesSQL = []string{
	"CREATE TABLE `leafen_sign_in_places` (" +
		"`owner_id` TEXT NOT NULL REFERENCES `users` (`id`) ON DELETE CASCADE, " +
		"`user_agent` TEXT NOT NULL, " +
		"`ip` TEXT NOT NULL, " +
		"`through` TEXT NOT NULL CHECK (`through` IN ('', 'app_password')), " +
		"`app_window` INTEGER NOT NULL CHECK (`app_window` IN (0, 1)), " +
		"`first_at` INTEGER NOT NULL, " +
		"`last_at` INTEGER NOT NULL CHECK (`last_at` >= `first_at`), " +
		"`sign_ins` INTEGER NOT NULL CHECK (`sign_ins` >= 1), " +
		"PRIMARY KEY (`owner_id`, `user_agent`, `ip`, `through`, `app_window`)) WITHOUT ROWID",
	// The log read once, in the order it is stored, each line counted as the
	// trigger below counts one: a GROUP BY would hold every line in memory to
	// sort them, 300 MB for a million.
	"INSERT INTO `leafen_sign_in_places` " +
		"SELECT `owner_id`, `user_agent`, `ip`, CASE WHEN `method` = 'app_password' THEN 'app_password' ELSE '' END, `app_window`, " +
		"`occurred_at`, `occurred_at`, 1 FROM `leafen_auth_audit_events` NOT INDEXED " +
		"WHERE `owner_id` IN (SELECT `id` FROM `users`) AND `outcome` = 'success' AND `phase` = 'verify' " +
		"ON CONFLICT (`owner_id`, `user_agent`, `ip`, `through`, `app_window`) DO UPDATE SET " +
		"`first_at` = min(`first_at`, excluded.`first_at`), `last_at` = max(`last_at`, excluded.`last_at`), `sign_ins` = `sign_ins` + 1",
	"CREATE TRIGGER `leafen_sign_in_places_insert` AFTER INSERT ON `leafen_auth_audit_events` " +
		"WHEN NEW.`owner_id` IS NOT NULL AND NEW.`outcome` = 'success' AND NEW.`phase` = 'verify' BEGIN " +
		"INSERT INTO `leafen_sign_in_places` VALUES (NEW.`owner_id`, NEW.`user_agent`, NEW.`ip`, " +
		"CASE WHEN NEW.`method` = 'app_password' THEN 'app_password' ELSE '' END, NEW.`app_window`, NEW.`occurred_at`, NEW.`occurred_at`, 1) " +
		"ON CONFLICT (`owner_id`, `user_agent`, `ip`, `through`, `app_window`) DO UPDATE SET " +
		"`first_at` = min(`first_at`, excluded.`first_at`), `last_at` = max(`last_at`, excluded.`last_at`), `sign_ins` = `sign_ins` + 1; END",
}

func ensureNativeSignInPlacesSchema(app core.App) error {
	for _, statement := range signInPlacesSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSignInPlacesSchema(app)
}

func validateNativeSignInPlacesSchema(app core.App) error {
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[name]] FROM pragma_table_info({:table})`).
		Bind(dbx.Params{"table": signInPlacesTable}).Column(&held); err != nil {
		return err
	}
	if strings.Join(held, ",") != "owner_id,user_agent,ip,through,app_window,first_at,last_at,sign_ins" {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + signInPlacesTable + " doesn't have the columns of where a person logs in from")
	}
	var counted int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]]
		WHERE [[type]] = 'trigger' AND [[name]] = {:trigger} AND [[tbl_name]] = {:log}`).
		Bind(dbx.Params{"trigger": signInPlacesTrigger, "log": authAuditEventsTable}).Row(&counted); err != nil {
		return err
	}
	if counted != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the login history doesn't count its lines in " + signInPlacesTable)
	}
	return nil
}
