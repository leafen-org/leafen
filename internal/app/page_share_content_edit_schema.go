package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1061: a full-page database is shared by its page, whose shares may give
// content edit (page_content_edit.go) — to someone, to a teamspace's owners,
// members and everyone else, and in a guest invitation waiting for an
// owner's say. The roles a column takes are SQLite's own check: each one here
// is made again beside the old, takes its values and then its name, so the
// tables stay where the shares' receipts and triggers find them. A guest
// invitation's role is checked with its kind, so that table is made again
// whole, as its indexes are.

const (
	nativePageShareContentEditVersion = 1061
	nativePageShareContentEditName    = "native_page_share_content_edit"
)

// contentEditRoleColumns are the columns made again: what each takes, what
// it holds where nothing is given, and the index reading it, dropped ahead.
var contentEditRoleColumns = []struct{ table, column, fallback, roles, index, indexed string }{
	{"leafen_page_permissions", "role", "view", "'view','comment','content_edit','edit','full_access'",
		pagePermissionActorPageIndex, "`workspace_id`, `principal_type`, `principal_id`, `page_id`, `role`"},
	{"leafen_page_teamspace_roles", "owner_role", "none", "'full_access','edit','content_edit','comment','view','none'", "", ""},
	{"leafen_page_teamspace_roles", "member_role", "none", "'full_access','edit','content_edit','comment','view','none'", "", ""},
	{"leafen_page_teamspace_roles", "open_role", "", "'','none','view','comment','content_edit','edit','full_access'", "", ""},
}

func ensureNativePageShareContentEditSchema(app core.App) error {
	statements := []string{}
	for _, held := range contentEditRoleColumns {
		next := held.column + "_next"
		statements = append(statements,
			"ALTER TABLE `"+held.table+"` ADD COLUMN `"+next+"` TEXT NOT NULL DEFAULT '"+held.fallback+"' CHECK (`"+next+"` IN ("+held.roles+"))",
			"UPDATE `"+held.table+"` SET `"+next+"` = `"+held.column+"` WHERE `"+held.column+"` != '"+held.fallback+"'")
		if held.index != "" {
			statements = append(statements, "DROP INDEX `"+held.index+"`")
		}
		statements = append(statements,
			"ALTER TABLE `"+held.table+"` DROP COLUMN `"+held.column+"`",
			"ALTER TABLE `"+held.table+"` RENAME COLUMN `"+next+"` TO `"+held.column+"`")
		if held.index != "" {
			statements = append(statements, "CREATE INDEX `"+held.index+"` ON `"+held.table+"` ("+held.indexed+")")
		}
	}
	for _, statement := range append(statements, accessRequestsContentEditStatements()...) {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePageShareContentEditSchema(app)
}

func accessRequestsContentEditStatements() []string {
	const columns = "`id`,`workspace_id`,`kind`,`requester_id`,`page_id`,`principal_type`,`principal_id`,`role`,`status`," +
		"`decided_by`,`decided_at`,`created_at`,`updated_at`,`message`,`container_id`"
	return []string{
		"CREATE TABLE `leafen_access_requests_next` (" +
			"`id` TEXT PRIMARY KEY NOT NULL CHECK (length(`id`) = 15), " +
			"`workspace_id` TEXT NOT NULL CHECK (length(`workspace_id`) > 0), " +
			"`kind` TEXT NOT NULL CHECK (`kind` IN ('page','member','guest','membership')), " +
			"`requester_id` TEXT NOT NULL CHECK (length(`requester_id`) > 0), " +
			"`page_id` TEXT NOT NULL DEFAULT '', " +
			"`principal_type` TEXT NOT NULL DEFAULT '', " +
			"`principal_id` TEXT NOT NULL DEFAULT '', " +
			"`role` TEXT NOT NULL CHECK (`role` IN ('view','comment','content_edit','edit','full_access','member')), " +
			"`status` TEXT NOT NULL CHECK (`status` IN ('pending','approved','declined')), " +
			"`decided_by` TEXT NOT NULL DEFAULT '', " +
			"`decided_at` INTEGER NOT NULL DEFAULT 0 CHECK (`decided_at` >= 0), " +
			"`created_at` INTEGER NOT NULL CHECK (`created_at` > 0), " +
			"`updated_at` INTEGER NOT NULL CHECK (`updated_at` > 0), " +
			"`message` TEXT NOT NULL DEFAULT '' CHECK (length(`message`) <= 1000), " +
			"`container_id` TEXT NOT NULL DEFAULT '', " +
			"CHECK ((`kind`='page' AND length(`page_id`) > 0 AND `principal_type`='' AND `role` IN ('view','comment','edit')) " +
			"OR (`kind`='guest' AND length(`page_id`) > 0 AND `principal_type` IN ('user','email') " +
			"AND length(`principal_id`) > 0 AND `role` IN ('view','comment','content_edit','edit','full_access')) " +
			"OR (`kind`='member' AND `page_id`='' AND `principal_type`='email' " +
			"AND length(`principal_id`) > 0 AND `role`='member') " +
			"OR (`kind`='membership' AND `page_id`='' AND `principal_type`='user' AND `principal_id`=`requester_id` AND `role`='member')), " +
			"CHECK ((`status`='pending') = (length(`decided_by`) = 0)))",
		"INSERT INTO `leafen_access_requests_next` (`rowid`," + columns + ") SELECT `rowid`," + columns + " FROM `leafen_access_requests`",
		"DROP TABLE `leafen_access_requests`",
		"ALTER TABLE `leafen_access_requests_next` RENAME TO `leafen_access_requests`",
		"CREATE UNIQUE INDEX `idx_leafen_access_requests_pending` ON `leafen_access_requests` " +
			"(`workspace_id`,`kind`,`page_id`,`requester_id`,`principal_id`) WHERE `status`='pending'",
		"CREATE INDEX `idx_leafen_access_requests_workspace` ON `leafen_access_requests` (`workspace_id`,`status`,`created_at`,`id`)",
		"CREATE INDEX `idx_leafen_access_requests_page` ON `leafen_access_requests` (`page_id`,`status`)",
		"CREATE INDEX `idx_leafen_access_requests_own_pending` ON `leafen_access_requests` " +
			"(`workspace_id`,`requester_id`,`status`,`kind`,`created_at` DESC,`id` DESC)",
		"CREATE INDEX `idx_leafen_workspace_deletion_access_requests` ON `leafen_access_requests` (`workspace_id`)",
		"CREATE INDEX `idx_leafen_account_cleanup_access_requests` ON `leafen_access_requests` (`requester_id`)",
	}
}

func validateNativePageShareContentEditSchema(app core.App) error {
	for _, table := range []string{"leafen_page_permissions", "leafen_page_teamspace_roles", "leafen_access_requests"} {
		held := ""
		if err := app.DB().NewQuery("SELECT COALESCE((SELECT `sql` FROM `sqlite_master` WHERE `type` = 'table' AND `name` = '" + table + "'), '')").
			Row(&held); err != nil {
			return err
		}
		if !strings.Contains(held, "'content_edit'") {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " takes no content edit")
		}
	}
	return nil
}
