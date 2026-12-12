package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 952 keeps a published site's pages in its tree's order
// (public_share_graph_order.go). A page or a database item put elsewhere
// among its neighbours queues itself in each live graph it is in, for the
// upkeep to work out its position again, and its own pages' after it. The
// pages already in a site, whose position was their ID, are queued so too:
// the upkeep settles one page a turn, each in a short write of its own, so a
// large site's come right a few at a time while the server goes on.

// publicSiteTreeOrderTriggers are the triggers by the table whose rows'
// places they follow.
var publicSiteTreeOrderTriggers = []struct{ name, table string }{
	{"leafen_public_share_graph_page_place", "leafen_pages"},
	{"leafen_public_share_graph_row_place", "leafen_database_rows"},
}

func ensureNativePublicSiteTreeOrderSchema(app core.App) error {
	for _, trigger := range publicSiteTreeOrderTriggers {
		if _, err := app.DB().NewQuery("CREATE TRIGGER IF NOT EXISTS `" + trigger.name + "`" + `
			AFTER UPDATE OF ` + "`position`" + ` ON ` + "`" + trigger.table + "`" + `
			WHEN OLD.` + "`position`" + ` IS NOT NEW.` + "`position`" + `
			BEGIN
				INSERT INTO ` + "`leafen_public_share_graph_jobs` (`share_link_id`, `page_id`, `queued_at`)" + `
				SELECT ` + "`member`.`share_link_id`, NEW.`id`, unixepoch('subsec')*1000" + `
				FROM ` + "`leafen_public_share_graph_memberships` `member`" + `
				JOIN ` + "`leafen_public_share_links` `link` ON `link`.`id` = `member`.`share_link_id`" + `
					AND ` + "`link`.`source_revision` = `member`.`source_revision` AND `link`.`enabled` = 1" + `
				WHERE ` + "`member`.`page_id` = NEW.`id` AND `member`.`root_page_id` != NEW.`id`" + `
				ON CONFLICT ` + "(`share_link_id`, `page_id`)" + ` DO NOTHING;
			END`).Execute(); err != nil {
			return err
		}
	}
	// The pages already in a live site, under its root, each settled anew.
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_public_share_graph_jobs}} ([[share_link_id]], [[page_id]], [[queued_at]])
		SELECT [[member]].[[share_link_id]], [[member]].[[page_id]], {:now}
		FROM {{leafen_public_share_graph_memberships}} [[member]]
		JOIN {{leafen_public_share_links}} [[link]] ON [[link]].[[id]] = [[member]].[[share_link_id]]
			AND [[link]].[[source_revision]] = [[member]].[[source_revision]] AND [[link]].[[enabled]] = 1
		WHERE [[member]].[[page_id]] != [[member]].[[root_page_id]]
		ON CONFLICT ([[share_link_id]], [[page_id]]) DO NOTHING
	`).Bind(dbx.Params{"now": time.Now().UnixMilli()}).Execute(); err != nil {
		return err
	}
	return validateNativePublicSiteTreeOrderSchema(app)
}

func validateNativePublicSiteTreeOrderSchema(app core.App) error {
	for _, trigger := range publicSiteTreeOrderTriggers {
		var found int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
			WHERE [[type]] = 'trigger' AND [[tbl_name]] = {:table} AND [[name]] = {:name}`).
			Bind(dbx.Params{"table": trigger.table, "name": trigger.name}).Row(&found); err != nil {
			return err
		}
		if found != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
