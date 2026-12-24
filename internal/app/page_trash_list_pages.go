package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The trash's lines are made from the pages in its trash, the pages under
// them and the pages above them (page_trash_list.go): where a line sits under
// a page in the trash and how deep it sits are read up its pages. Those are
// read alone, as the reader's start-up read gives them, rather than every
// page the reader reads in every workspace they are in and then those of
// this one (2026-12-12, a NAS-class server: a window of a trash of 4,242
// pages and 10,000 database pages took 9.3-11.4 s reading the workspace
// whole and its database pages a hundred at a time, 3.2-3.3 s since).

// trashListPageIDs are the workspace's pages the trash's lines are made from:
// each in its trash and every page under them, and every page above those
// and above the pages holding its database pages and databases (holders). A
// wiki's pages sit under one another by the wiki's own record
// (loadWikiPageMetadataSet), so a wiki's pages come all together, with the
// page holding it, once one of them or that page does.
func trashListPageIDs(app core.App, workspaceID string, holders []string) ([]string, error) {
	encoded, err := json.Marshal(holders)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	err = app.DB().NewQuery(`
		WITH RECURSIVE [[below]] ([[id]]) AS (
			SELECT [[trashed]].[[id]] FROM {{leafen_pages}} AS [[trashed]] INDEXED BY [[idx_leafen_pages_workspace_trash_id]]
			WHERE [[trashed]].[[workspace]] = {:workspaceId} AND [[trashed]].[[in_trash]] = 1
			UNION
			SELECT [[child]].[[id]] FROM [[below]]
			JOIN {{leafen_pages}} AS [[child]] ON [[child]].[[parent_id]] = [[below]].[[id]] AND [[child]].[[data_source_id]] = ''
			UNION
			SELECT [[wiki_page]].[[id]] FROM [[below]]
			JOIN {{leafen_data_sources}} AS [[wiki]] ON [[wiki]].[[page_id]] = [[below]].[[id]] AND [[wiki]].[[wiki]] = 1
			JOIN {{leafen_database_rows}} AS [[wiki_page]] ON [[wiki_page]].[[page_id]] = [[wiki]].[[page_id]]
				AND [[wiki_page]].[[data_source_id]] = [[wiki]].[[id]]
		),
		[[above]] ([[id]]) AS (
			SELECT [[id]] FROM [[below]]
			UNION
			SELECT [[value]] FROM json_each({:holders})
			UNION
			SELECT [[page]].[[parent_id]] FROM [[above]]
			JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[above]].[[id]]
			WHERE [[page]].[[parent_id]] != ''
			UNION
			SELECT [[wiki]].[[page_id]] FROM [[above]]
			JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[above]].[[id]]
			JOIN {{leafen_data_sources}} AS [[wiki]] ON [[wiki]].[[id]] = [[page]].[[data_source_id]] AND [[wiki]].[[wiki]] = 1
		)
		SELECT [[id]] FROM [[above]]
		UNION
		SELECT [[wiki_page]].[[id]] FROM [[above]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[above]].[[id]]
		JOIN {{leafen_data_sources}} AS [[wiki]] ON [[wiki]].[[id]] = [[page]].[[data_source_id]] AND [[wiki]].[[wiki]] = 1
		JOIN {{leafen_database_rows}} AS [[wiki_page]] ON [[wiki_page]].[[page_id]] = [[wiki]].[[page_id]]
			AND [[wiki_page]].[[data_source_id]] = [[wiki]].[[id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "holders": string(encoded)}).Column(&ids)
	return ids, err
}

// trashListPageColumnsSQL is what the trash's rule reads of each of those
// pages: where it sits, when it went to the trash, its last edit, whether
// it is a full-page database's signpost and whether it holds nothing
// (page_trash_holds_nothing.go). Read with each page's content and
// what the sidebar shows of it, a window's read took longer the longer the
// trash; the lines a window shows are read whole after (nameTrashPageLines).
var trashListPageColumnsSQL = `[[page]].[[id]], [[page]].[[workspace]], [[page]].[[title]], [[page]].[[parent_id]],
			[[page]].[[in_trash]], [[page]].[[trashed_at]], [[page]].[[created_by]], [[page]].[[last_edited_by]],
			[[page]].[[updated]], [[page]].[[created]],
			` + databasePageSignpostSQL + ` AS [[moved_database]],
			` + trashedPageHoldsNothingSQL + ` AS [[holds_nothing]]`

// readTrashListPageRows reads the pages the trash's lines are made from
// (trashListPageIDs) that the reader's start-up read gives them, as they
// stand in the trash (trashListPageColumnsSQL), in one read snapshot.
func readTrashListPageRows(ctx context.Context, app core.App, principalID, workspaceID string, holders []string) ([]storedBootstrapPage, error) {
	stored := []storedBootstrapPage{}
	err := runReadSnapshot(ctx, app, func(txApp core.App) error {
		ids, err := trashListPageIDs(txApp, workspaceID, holders)
		if err != nil || len(ids) == 0 {
			return err
		}
		stored, err = readReaderBootstrapPageRowsAmong(txApp, trashListPageColumnsSQL, principalID, workspaceID, ids)
		return err
	})
	return stored, err
}
