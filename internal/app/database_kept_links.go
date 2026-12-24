package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The sources of other databases a database shows are its links. Those it
// holds already stay through every write of it, whatever has become of the
// databases that own them and whoever writes: one in the trash, which the
// page shows to read only, and one the writer can't open, whose tab says so
// to them. A link the database didn't hold is a new one: its writer opens the
// database it links, out of the trash.
//
// What a database holds is what the server keeps of it: its block on the
// page, or, coming back, what the trash kept of it — of a database deleted
// from its page (deleted_databases.go) or of a block in the trash
// (block_trash.go) — or, of one that only links others, which goes to no
// trash as its page's editor takes it away, what the page's history kept
// (database_taken_away_links.go). So a database comes back with its rows whatever became
// of the others it showed, as it would stand had it stayed: linking the one
// that is in the trash or closed to who brings it back, and the one in its
// 30 days after a deletion for good out of sight, whose tabs come back with
// it (database_gone_links_live.go). Only one gone for good leaves, its tabs
// with it. Before, a database linking one that was in the trash, gone or
// closed to who restored it was refused, and stayed in the trash until its
// own rows went with it at the end of its 30 days.

// keptDatabaseLinks are, by the database block a change writes, what each
// held before it.
type keptDatabaseLinks map[string]keptDatabaseBlock

type keptDatabaseBlock struct {
	content databaseContainerBlockContent
	// returning says the block comes back out of the trash, views the tabs
	// and widgets of other databases' sources the trash kept of it.
	returning bool
	views     []graphDatabaseView
	// takenAwayViews reads those of one the page's history kept, the first
	// time they are asked for; nil for any other.
	takenAwayViews func() ([]graphDatabaseView, error)
}

// loadKeptDatabaseBlock is what the server keeps of a database block, as it
// stands on the page or in the trash; trashID names it there, where it comes
// back under another ID.
func loadKeptDatabaseBlock(app core.App, pageID, blockID, trashID string) (keptDatabaseBlock, bool, error) {
	kept, raw := keptDatabaseBlock{}, ""
	found, err := queryRow(app.DB().NewQuery(`
		SELECT [[content]] FROM {{leafen_blocks}}
		WHERE [[id]] = {:id} AND [[page_id]] = {:pageId} AND [[type]] = {:type}
	`).Bind(dbx.Params{"id": blockID, "pageId": pageID, "type": graphBlockTypeInlineDatabase}), &raw)
	if err != nil {
		return kept, false, err
	}
	if !found {
		if trashID == "" {
			trashID = blockID
		}
		if raw, kept.views, found, err = loadTrashedDatabaseBlock(app, pageID, trashID); err == nil && !found {
			raw, kept.takenAwayViews, found, err = loadTakenAwayLinkedDatabase(app, pageID, blockID)
		}
		if err != nil || !found {
			return kept, false, err
		}
		kept.returning = true
	}
	if kept.content, err = parseDatabaseContainerBlockContent(json.RawMessage(raw)); err != nil {
		return keptDatabaseBlock{}, false, nil
	}
	return kept, true, nil
}

// loadTrashedDatabaseBlock is the content a page's database block left with
// and its views of other databases' sources, as the trash keeps them.
func loadTrashedDatabaseBlock(app core.App, pageID, blockID string) (string, []graphDatabaseView, bool, error) {
	views := []graphDatabaseView{}
	content, linkedViews := "", ""
	found, err := queryRow(app.DB().NewQuery(`
		SELECT [[block_content]], [[linked_views]] FROM {{leafen_deleted_databases}}
		WHERE [[block_id]] = {:id} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"id": blockID, "pageId": pageID}), &content, &linkedViews)
	if err != nil {
		return "", nil, false, err
	}
	if found {
		err = json.Unmarshal([]byte(linkedViews), &views)
		return content, views, true, err
	}
	entry := ""
	found, err = queryRow(app.DB().NewQuery(`
		SELECT [[tombstone]].[[snapshot_json]] FROM {{leafen_database_container_trash}} AS [[trash]]
		JOIN {{leafen_block_trash_tombstones}} AS [[tombstone]] ON [[tombstone]].[[root_block_id]] = [[trash]].[[root_block_id]]
		WHERE [[trash]].[[container_id]] = {:id} AND [[tombstone]].[[page_id]] = {:pageId}
	`).Bind(dbx.Params{"id": blockID, "pageId": pageID}), &entry)
	if err != nil || !found {
		return "", nil, false, err
	}
	snapshot := recoverableBlockTrashSnapshot{}
	if err := json.Unmarshal([]byte(entry), &snapshot); err != nil {
		return "", nil, false, err
	}
	for _, block := range snapshot.Blocks {
		if block.ID != blockID || block.Type != graphBlockTypeInlineDatabase {
			continue
		}
		for _, view := range snapshot.Views {
			if view.ContainerID == blockID {
				views = append(views, view)
			}
		}
		return string(block.Content), views, true, nil
	}
	return "", nil, false, nil
}

// through is the database a database block linked a source of another
// through before the change that writes it, and whether it linked it.
func (kept keptDatabaseLinks) through(blockID, dataSourceID string) (string, bool) {
	sourceContainerID, linked := kept[blockID].content.linkedSourceContainers()[dataSourceID]
	return sourceContainerID, linked
}

// returnView has a view its writer can't open the source of come back as the
// trash kept it, and says whether it is one: a writer brings back what the
// database held, and changes only what they open.
func (kept keptDatabaseLinks) returnView(blockID string, view *graphDatabaseView) (bool, error) {
	views := kept[blockID].views
	if read := kept[blockID].takenAwayViews; read != nil {
		var err error
		if views, err = read(); err != nil {
			return false, err
		}
	}
	index := slices.IndexFunc(views, func(held graphDatabaseView) bool {
		return held.ID == view.ID && held.DataSourceID == view.DataSourceID
	})
	if index < 0 {
		return false, nil
	}
	view.Type, view.Name, view.Position = views[index].Type, views[index].Name, views[index].Position
	view.Config = views[index].Config
	return true, nil
}

// dataSourcesGoneForGood are those of some data sources the workspace holds
// no longer, their rows gone with them.
func dataSourcesGoneForGood(app core.App, workspaceID string, ids []string) (map[string]bool, error) {
	gone := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return gone, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	found := []string{}
	if err := queryColumn(app.DB().NewQuery(`
		SELECT DISTINCT [[named]].[[value]] FROM json_each({:ids}) AS [[named]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_data_sources}} AS [[source]]
			WHERE [[source]].[[id]] = [[named]].[[value]] AND [[source]].[[workspace_id]] = {:workspaceId})
	`).Bind(dbx.Params{"ids": string(encoded), "workspaceId": workspaceID}), &found); err != nil {
		return nil, err
	}
	for _, id := range found {
		gone[id] = true
	}
	return gone, nil
}

// loadKeptLinkReference is the source a link a database holds names, where it
// stands now; one gone for good, which only a linked database with nothing
// else to show keeps naming, stands on no page.
func loadKeptLinkReference(
	app core.App, owner, workspaceID, sourceContainerID, dataSourceID string,
) (linkedDatabaseReferenceRow, error) {
	row := linkedDatabaseReferenceRow{
		SourceContainerID: sourceContainerID, OwnerID: owner, WorkspaceID: workspaceID, DataSourceID: dataSourceID,
	}
	_, err := queryRow(app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_data_sources}}
		WHERE [[id]] = {:id} AND [[owner]] = {:owner} AND [[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{"id": dataSourceID, "owner": owner, "workspaceId": workspaceID}), &row.SourcePageID)
	return row, err
}
