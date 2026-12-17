package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 978 keeps the number of the pages' people, which the server's
// services page shows its administrators (administrator_services.go), as
// they change: each account that owns or is in a workspace there, once, but
// for an app's own workspace and one being deleted, and never a connection's
// own account. Counted afresh at each opening, the line took longer the more
// members the server's workspaces held; now each change that can make
// someone one of them or no longer one — a member joining or leaving, a
// workspace's owner changing, a workspace made, deleted or set to be
// deleted or back, an app taking a workspace as its own or letting it go, an
// account becoming a connection's or no longer — moves the count by those it
// makes so, asking of each person it touches only their own workspaces.

const nativePagePeopleCountChecksum = "bd097715b1c33c7054e048e1ca0569d1bc6693efde94d0837e709191a694fce0"

const pagePeopleCountTable = "leafen_page_people_count"

// pagePeopleCountedSQL is true for the workspace row bound as workspace
// when its people count: not one being deleted, not an app's own.
func pagePeopleCountedSQL(workspace string) string {
	return workspace + ".`deletion_job_id` = '' AND NOT EXISTS (SELECT 1 FROM `leafen_app_workspaces` `app_own` " +
		"WHERE `app_own`.`workspace_id` = " + workspace + ".`id`)"
}

// pageWorkspaceCountedSQL is true when the workspace with the id given is
// there and its people count.
func pageWorkspaceCountedSQL(id string) string {
	return "EXISTS (SELECT 1 FROM `leafen_workspaces` `counted` WHERE `counted`.`id` = " + id +
		" AND " + pagePeopleCountedSQL("`counted`") + ")"
}

// pagePersonLinkedSQL is true when person is in, or owns, a workspace whose
// people count, their membership of the workspace memberOf and their
// owning of the workspace ownerOf left out (an empty text for none): what
// makes them one of the pages' people besides the change at hand.
func pagePersonLinkedSQL(person, memberOf, ownerOf string) string {
	return "(EXISTS (SELECT 1 FROM `leafen_workspace_memberships` `linked_member` " +
		"JOIN `leafen_workspaces` `linked_workspace` ON `linked_workspace`.`id` = `linked_member`.`workspace_id` " +
		"WHERE `linked_member`.`user_id` = " + person + " AND `linked_member`.`workspace_id` != " + memberOf +
		" AND " + pagePeopleCountedSQL("`linked_workspace`") + ") " +
		"OR EXISTS (SELECT 1 FROM `leafen_workspaces` `linked_owned` " +
		"WHERE `linked_owned`.`workspace_owner` = " + person + " AND `linked_owned`.`id` != " + ownerOf +
		" AND " + pagePeopleCountedSQL("`linked_owned`") + "))"
}

// connectionAccountSQL is integrationAccountSQL as a trigger writes it.
func connectionAccountSQL(person string) string {
	return "EXISTS (SELECT 1 FROM `leafen_integration_accounts` `connection_account` " +
		"WHERE `connection_account`.`user_id` = " + person + ")"
}

// pagePeopleMoveSQL moves the count by sign for each of those the query
// people names (as person) who is no connection's account and is in or owns
// no workspace whose people count besides the change (memberOf, ownerOf):
// one a change adds (+) was none of the pages' people before it, one it
// takes away (-) is none after it.
func pagePeopleMoveSQL(sign, people, memberOf, ownerOf string) string {
	return "UPDATE `" + pagePeopleCountTable + "` SET `people` = `people` " + sign + " (SELECT COUNT(*) FROM (" + people + ") `moved` " +
		"WHERE `moved`.`person` != '' AND NOT " + connectionAccountSQL("`moved`.`person`") +
		" AND NOT " + pagePersonLinkedSQL("`moved`.`person`", memberOf, ownerOf) + ") WHERE `id` = 'current';"
}

// pageWorkspacePeopleSQL names a workspace's owner and its members.
func pageWorkspacePeopleSQL(owner, workspace string) string {
	return "SELECT " + owner + " AS `person` UNION SELECT `user_id` FROM `leafen_workspace_memberships` WHERE `workspace_id` = " + workspace
}

// pageWorkspaceOwnerSQL is the owner of the workspace with the id given.
func pageWorkspaceOwnerSQL(id string) string {
	return "(SELECT `workspace_owner` FROM `leafen_workspaces` WHERE `id` = " + id + ")"
}

// pagePeopleCountTriggers are the changes that move the count. No row of a
// workspace's members, of an app's own workspaces or of the connections'
// accounts changes whom it names; a workspace changes its owner and whether
// it is being deleted, in one change or two.
var pagePeopleCountTriggers = []struct{ name, sql string }{
	{"leafen_page_people_member_insert", "AFTER INSERT ON `leafen_workspace_memberships` WHEN " +
		pageWorkspaceCountedSQL("NEW.`workspace_id`") + " BEGIN " +
		pagePeopleMoveSQL("+", "SELECT NEW.`user_id` AS `person`", "NEW.`workspace_id`", "''") + " END"},
	{"leafen_page_people_member_delete", "AFTER DELETE ON `leafen_workspace_memberships` WHEN " +
		pageWorkspaceCountedSQL("OLD.`workspace_id`") + " BEGIN " +
		pagePeopleMoveSQL("-", "SELECT OLD.`user_id` AS `person`", "''", "''") + " END"},
	{"leafen_page_people_workspace_insert", "AFTER INSERT ON `leafen_workspaces` WHEN " + pagePeopleCountedSQL("NEW") + " BEGIN " +
		pagePeopleMoveSQL("+", pageWorkspacePeopleSQL("NEW.`workspace_owner`", "NEW.`id`"), "NEW.`id`", "NEW.`id`") + " END"},
	{"leafen_page_people_workspace_delete", "AFTER DELETE ON `leafen_workspaces` WHEN " + pagePeopleCountedSQL("OLD") + " BEGIN " +
		pagePeopleMoveSQL("-", pageWorkspacePeopleSQL("OLD.`workspace_owner`", "OLD.`id`"), "''", "''") + " END"},
	{"leafen_page_people_workspace_owner", "AFTER UPDATE OF `workspace_owner` ON `leafen_workspaces` " +
		"WHEN OLD.`workspace_owner` IS NOT NEW.`workspace_owner` AND OLD.`deletion_job_id` = '' AND " + pagePeopleCountedSQL("NEW") + " BEGIN " +
		pagePeopleMoveSQL("-", "SELECT OLD.`workspace_owner` AS `person`", "''", "''") + " " +
		pagePeopleMoveSQL("+", "SELECT NEW.`workspace_owner` AS `person`", "''", "NEW.`id`") + " END"},
	{"leafen_page_people_workspace_deleting", "AFTER UPDATE OF `deletion_job_id` ON `leafen_workspaces` " +
		"WHEN OLD.`deletion_job_id` = '' AND NEW.`deletion_job_id` != '' AND " + pagePeopleCountedSQL("OLD") + " BEGIN " +
		pagePeopleMoveSQL("-", pageWorkspacePeopleSQL("OLD.`workspace_owner`", "OLD.`id`"), "''", "''") + " END"},
	{"leafen_page_people_workspace_kept", "AFTER UPDATE OF `deletion_job_id` ON `leafen_workspaces` " +
		"WHEN OLD.`deletion_job_id` != '' AND " + pagePeopleCountedSQL("NEW") + " BEGIN " +
		pagePeopleMoveSQL("+", pageWorkspacePeopleSQL("NEW.`workspace_owner`", "NEW.`id`"), "NEW.`id`", "NEW.`id`") + " END"},
	{"leafen_page_people_app_insert", "AFTER INSERT ON `leafen_app_workspaces` WHEN EXISTS (SELECT 1 FROM `leafen_workspaces` `taken` " +
		"WHERE `taken`.`id` = NEW.`workspace_id` AND `taken`.`deletion_job_id` = '') BEGIN " +
		pagePeopleMoveSQL("-", pageWorkspacePeopleSQL(pageWorkspaceOwnerSQL("NEW.`workspace_id`"), "NEW.`workspace_id`"), "''", "''") + " END"},
	{"leafen_page_people_app_delete", "AFTER DELETE ON `leafen_app_workspaces` WHEN " + pageWorkspaceCountedSQL("OLD.`workspace_id`") + " BEGIN " +
		pagePeopleMoveSQL("+", pageWorkspacePeopleSQL(pageWorkspaceOwnerSQL("OLD.`workspace_id`"), "OLD.`workspace_id`"),
			"OLD.`workspace_id`", "OLD.`workspace_id`") + " END"},
	{"leafen_page_people_connection_insert", "AFTER INSERT ON `leafen_integration_accounts` WHEN " +
		pagePersonLinkedSQL("NEW.`user_id`", "''", "''") + " BEGIN " +
		"UPDATE `" + pagePeopleCountTable + "` SET `people` = `people` - 1 WHERE `id` = 'current'; END"},
	{"leafen_page_people_connection_delete", "AFTER DELETE ON `leafen_integration_accounts` WHEN " +
		pagePersonLinkedSQL("OLD.`user_id`", "''", "''") + " AND NOT " + connectionAccountSQL("OLD.`user_id`") + " BEGIN " +
		"UPDATE `" + pagePeopleCountTable + "` SET `people` = `people` + 1 WHERE `id` = 'current'; END"},
}

func ensureNativePagePeopleCountSchema(app core.App) error {
	statements := []string{
		"CREATE TABLE `" + pagePeopleCountTable + "` (`id` TEXT PRIMARY KEY NOT NULL CHECK (`id` = 'current'), `people` INTEGER NOT NULL)",
		// Counted once as the services page counted at each opening, then
		// kept by the triggers.
		"INSERT INTO `" + pagePeopleCountTable + "` (`id`, `people`) VALUES ('current', (" +
			"WITH `counted_workspace` (`id`) AS MATERIALIZED (SELECT `workspace`.`id` FROM `leafen_workspaces` `workspace` " +
			"WHERE " + pagePeopleCountedSQL("`workspace`") + ") " +
			"SELECT COUNT(*) FROM (SELECT `workspace`.`workspace_owner` AS `person` FROM `leafen_workspaces` `workspace` " +
			"JOIN `counted_workspace` ON `counted_workspace`.`id` = `workspace`.`id` " +
			"UNION SELECT `member`.`user_id` FROM `leafen_workspace_memberships` `member` " +
			"WHERE `member`.`workspace_id` IN `counted_workspace`) `counted_person` " +
			"WHERE `counted_person`.`person` != '' AND NOT " + connectionAccountSQL("`counted_person`.`person`") + "))",
	}
	for _, trigger := range pagePeopleCountTriggers {
		statements = append(statements, "CREATE TRIGGER `"+trigger.name+"` "+trigger.sql)
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePagePeopleCountSchema(app)
}

func validateNativePagePeopleCountSchema(app core.App) error {
	var tables, rows, triggers int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM `sqlite_master` WHERE `type` = 'table' AND `name` = {:table}").
		Bind(dbx.Params{"table": pagePeopleCountTable}).Row(&tables); err != nil {
		return err
	}
	if tables != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM `" + pagePeopleCountTable + "` WHERE `id` = 'current'").Row(&rows); err != nil {
		return err
	}
	names := make([]string, 0, len(pagePeopleCountTriggers))
	for _, trigger := range pagePeopleCountTriggers {
		names = append(names, "'"+trigger.name+"'")
	}
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM `sqlite_master` WHERE `type` = 'trigger' AND `name` IN (" +
		strings.Join(names, ",") + ")").Row(&triggers); err != nil {
		return err
	}
	if rows != 1 || triggers != len(pagePeopleCountTriggers) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
