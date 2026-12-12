package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 945 has the trash's own records move the workspace's content
// revision, as every other record a workspace's content is read from does. A
// database row, a property, a database's block, a data source kept in its
// database and a database deleted from its page each go to the trash and come
// back by a record of their own (pageInTrashSQL and
// databasePropertyNotTrashedSQL read them), and a row's goes with no other
// change. A workspace's export and a legal hold's export are named by that
// revision and stop when it moves under them, so a row sent to the trash or
// brought back left a hold's next export the one made before, with the row as
// it stood then.

// workspaceContentRevisionTrashTables are the trash's records, each with how
// a trigger finds the workspace of the row it fires on (row is NEW or OLD).
var workspaceContentRevisionTrashTables = []struct {
	table     string
	workspace func(row string) string
}{
	{"leafen_database_row_trash", workspaceContentRevisionOwnColumn},
	{"leafen_database_property_trash", workspaceContentRevisionOwnColumn},
	{"leafen_data_source_trash_in_place", workspaceContentRevisionOwnColumn},
	{"leafen_deleted_databases", workspaceContentRevisionOwnColumn},
	// A database's block in the trash names its container, which names the
	// workspace.
	{"leafen_database_container_trash", func(row string) string {
		return "(SELECT `workspace_id` FROM `leafen_database_containers` WHERE `id` = " + row + ".`container_id`)"
	}},
}

func workspaceContentRevisionOwnColumn(row string) string {
	return row + ".`workspace_id`"
}

func workspaceContentRevisionTrashTrigger(table, event string) string {
	return "leafen_workspace_revision_" + table + "_" + event
}

func ensureNativeWorkspaceContentRevisionTrashSchema(app core.App) error {
	for _, trash := range workspaceContentRevisionTrashTables {
		for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
			row := "NEW"
			if event == "DELETE" {
				row = "OLD"
			}
			statement := "CREATE TRIGGER IF NOT EXISTS `" + workspaceContentRevisionTrashTrigger(trash.table, event) + "` " +
				"AFTER " + event + " ON `" + trash.table + "` BEGIN " +
				"UPDATE `leafen_workspace_content_revisions` SET `revision` = `revision` + 1 " +
				"WHERE `workspace_id` = " + trash.workspace(row) + "; END"
			if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
				return err
			}
		}
	}
	return validateNativeWorkspaceContentRevisionTrashSchema(app)
}

func validateNativeWorkspaceContentRevisionTrashSchema(app core.App) error {
	for _, trash := range workspaceContentRevisionTrashTables {
		for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
			var triggers int
			if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
				WHERE [[type]] = 'trigger' AND [[tbl_name]] = {:table} AND [[name]] = {:name}`).
				Bind(dbx.Params{"table": trash.table, "name": workspaceContentRevisionTrashTrigger(trash.table, event)}).
				Row(&triggers); err != nil {
				return err
			}
			if triggers != 1 {
				return errors.New(errorCodeSchemaMigrationHistoryInvalid)
			}
		}
	}
	return nil
}
