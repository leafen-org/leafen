package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's page stands in someone's sidebar and library on its own where
// it is shared with them so (bootstrap_shared_database_pages.go), is a
// favorite of theirs, or holds a database that is
// (bootstrap_database_page_favorites.go). The lists leave it out while it is
// in the trash or archived, but the page list doesn't hold it, so no change
// of the list said it went or came back: a row someone else sent to the trash
// stood on in its reader's open sidebar, opening on its trash banner, and one
// brought back was missing from it, till the screen was loaded again
// (2026-12-30). Its going and coming back are changes of the list for such a
// page (notePageListChange), which the screens following it read as they read
// any other (bootstrapPageChanges). A page that only a database's rule gives
// its reader is in no list, and one nobody lists tells nobody.

// noteRowsListedAloneChanged notes, of the database pages given, those that
// stand in someone's list on their own as changes of the page list. One that
// was ever a favorite counts: the trash has taken it out of favorites by then.
// A guest's screen follows the workspace's content alone, which a page of a
// database doesn't move as it is archived (a page of the list does): it moves
// here, or the guest a row was shared with went on seeing it.
func noteRowsListedAloneChanged(app core.App, rowIDs []string) error {
	if len(rowIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return err
	}
	listed := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[value]] FROM json_each({:ids}) AS [[row]]
		WHERE EXISTS (SELECT 1 FROM {{leafen_page_permissions}} AS [[permission]]
				WHERE [[permission]].[[page_id]] = [[row]].[[value]] AND [[permission]].[[rule_id]] = '')
			OR EXISTS (SELECT 1 FROM {{leafen_page_favorites}} AS [[favorite]]
				WHERE [[favorite]].[[page_id]] = [[row]].[[value]])
			OR EXISTS (SELECT 1 FROM {{leafen_database_containers}} AS [[inside]]
				JOIN {{leafen_database_favorites}} AS [[inside_favorite]]
					ON [[inside_favorite]].[[container_id]] = [[inside]].[[id]] AND [[inside_favorite]].[[favorite]] = 1
				WHERE [[inside]].[[page_id]] = [[row]].[[value]])
			OR EXISTS (SELECT 1 FROM {{leafen_public_share_links}} AS [[link]]
				JOIN {{leafen_page_link_visitors}} AS [[visitor]] ON [[visitor]].[[link_id]] = [[link]].[[id]]
				WHERE [[link]].[[root_page_id]] = [[row]].[[value]])
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&listed); err != nil {
		return err
	}
	if len(listed) == 0 {
		return nil
	}
	for _, rowID := range listed {
		if err := notePageListChange(app, rowID); err != nil {
			return err
		}
	}
	if encoded, err = json.Marshal(listed); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_workspace_content_revisions}} SET [[revision]] = [[revision]] + 1
		WHERE [[workspace_id]] IN (SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})))
	`).Bind(dbx.Params{"ids": string(encoded)}).Execute()
	return err
}
