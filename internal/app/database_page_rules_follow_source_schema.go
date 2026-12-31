package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1060: a database moved to another page takes its page rules along, as it
// does its settings and sprints. They stayed with the page it left: the
// database had no rule where it went, one made there again was refused by the
// one left behind, and a row's next change took from the people the rule
// named what it had given them.
//
// Rules left behind go to where their database is now, and keep giving there
// what they do still. Whom they would let in besides waits for the
// workspace's owner: an update opens nothing by itself
// (page_rules_put_back.go).

const (
	nativePageRulesFollowDatabaseVersion = 1060
	nativePageRulesFollowDatabaseName    = "native_page_rules_follow_database"

	databaseSettingsFollowSourceTrigger = "leafen_database_settings_follow_source"
)

// databaseRecordsOfSourcePage are the tables 1060 has go along with a data
// source, each keeping its page beside it.
var databaseRecordsOfSourcePage = []string{"leafen_database_task_features", "leafen_database_sprints", "leafen_database_page_rules"}

func ensureNativePageRulesFollowDatabaseSchema(app core.App) error {
	follow := ""
	for _, table := range databaseRecordsOfSourcePage {
		follow += "UPDATE `" + table + "` SET `page_id` = NEW.`page_id` WHERE `data_source_id` = NEW.`id` AND `page_id` != NEW.`page_id`; "
	}
	for _, statement := range []string{
		"DROP TRIGGER IF EXISTS `" + databaseSettingsFollowSourceTrigger + "`",
		"CREATE TRIGGER `" + databaseSettingsFollowSourceTrigger + "` AFTER UPDATE OF `page_id` ON `leafen_data_sources` " +
			"WHEN OLD.`page_id` IS NOT NEW.`page_id` AND NEW.`page_id` != '' BEGIN " + follow + "END",
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePageRulesFollowDatabaseSchema(app)
}

// bringPageRulesToTheirDatabases puts the rules left behind where their
// databases are, and has them give what they do but what the owner is asked
// about first. A rule whose database is gone for good gives nothing and is
// left as it is; one of a database in the trash is put back too, and asked
// about once that is out.
func bringPageRulesToTheirDatabases(app core.App) error {
	const behind = `FROM {{leafen_data_sources}} [[source]] WHERE [[source]].[[id]] = {{leafen_database_page_rules}}.[[data_source_id]]
		AND [[source]].[[page_id]] != '' AND [[source]].[[page_id]] != {{leafen_database_page_rules}}.[[page_id]]`
	sources := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[data_source_id]] FROM {{leafen_database_page_rules}}
		WHERE EXISTS (SELECT 1 ` + behind + `) ORDER BY [[data_source_id]]`).Column(&sources); err != nil {
		return err
	}
	for _, sourceID := range sources {
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_page_rules}}
			SET ([[owner]], [[workspace_id]], [[page_id]]) = (SELECT [[source]].[[owner]], [[source]].[[workspace_id]], [[source]].[[page_id]] ` + behind + `)
			WHERE [[data_source_id]] = {:sourceId} AND EXISTS (SELECT 1 ` + behind + `)`).
			Bind(dbx.Params{"sourceId": sourceID}).Execute(); err != nil {
			return err
		}
		if err := askBeforeRulesPutBackOpen(app, sourceID); err != nil {
			return err
		}
		if err := reconcileDatabasePageRuleGrants(app, sourceID, ""); err != nil {
			return err
		}
	}
	if len(sources) == 0 {
		return nil
	}
	// Whom the server names there as who they are once it is up waits as well.
	return holdPeopleRuleOpeningsIn(app, sources)
}

func validateNativePageRulesFollowDatabaseSchema(app core.App) error {
	held := ""
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[name]] = '` +
		databaseSettingsFollowSourceTrigger + `'`).Row(&held); err != nil {
		return err
	}
	for _, table := range databaseRecordsOfSourcePage {
		if !strings.Contains(held, "UPDATE `"+table+"`") {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": a moved database leaves " + table + " behind")
		}
	}
	return nil
}
