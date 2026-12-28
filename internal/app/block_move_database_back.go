package app

import (
	"encoding/json"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The way back of a database a move carried brings back all of it, not only
// what the move listed as it went. Stuck, it may wait a day and more while
// the rest of its two pages takes changes (undo_hold_database_lock.go), and
// some of the database may be gone by then — a template whose 30 days in the
// trash ended — or, whatever wrote it, be new on the page it went to:
//
//   - one the list names goes back only while it stands there as itself. Its
//     rowid alone doesn't say so: once its record is gone, another's may take
//     the number. One gone is passed. Counted as a conflict, a single one
//     kept the whole way back from ever ending.
//   - the list through, what is left there of the database is looked for as
//     the move looked for it on the page it came from, and goes back too. The
//     way back ends once nothing of it is left there.

func advanceBlockMoveDatabaseRollback(app core.App, job storedBlockMoveJob) (bool, error) {
	items, err := loadBlockMoveDatabaseTransferWindow(app, job.ID, true)
	if err != nil {
		return false, err
	}
	if len(items) == 0 {
		if items, err = takeBlockMoveDatabaseLeftThere(app, job); err != nil {
			return false, err
		}
	}
	if len(items) == 0 {
		return true, nil
	}
	if err := transferBlockMoveDatabaseItems(app, job, items, true); err != nil {
		return false, err
	}
	return false, touchBlockMoveDatabaseProgress(app, job)
}

// takeBlockMoveDatabaseLeftThere lists a window of what still stands on the
// page a move went to of the databases it carried, none left once it is empty.
func takeBlockMoveDatabaseLeftThere(app core.App, job storedBlockMoveJob) ([]storedBlockMoveDatabaseItem, error) {
	sources := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]] FROM {{leafen_block_move_database_scopes}}
		WHERE [[job_id]]={:jobId} ORDER BY [[data_source_id]]
	`).Bind(dbx.Params{"jobId": job.ID}).Column(&sources); err != nil {
		return nil, err
	}
	// A data source moved without its views left them, with their forms, where it was.
	payload, sourceMove, err := loadDataSourceMovePayload(app, job.ID)
	if err != nil {
		return nil, err
	}
	for _, sourceID := range sources {
		for lane := range blockMoveDatabaseLaneCount {
			if sourceMove && !payload.MoveViews && dataSourceMoveKeepsLane(lane) {
				continue
			}
			query, err := blockMoveDatabaseLeftThereQuery(lane)
			if err != nil {
				return nil, err
			}
			items := []storedBlockMoveDatabaseItem{}
			if err := app.DB().NewQuery(query).Bind(dbx.Params{
				"ownerId": job.sourceOwner(), "pageId": job.DestinationPageID, "fromPageId": job.SourcePageID,
				"dataSourceId": sourceID, "cursor": 0, "limit": maxBlockMoveItemsPerTurn,
			}).All(&items); err != nil {
				return nil, err
			}
			if len(items) == 0 {
				continue
			}
			for index := range items {
				items[index].JobID, items[index].DataSourceID, items[index].Lane, items[index].Moved = job.ID, sourceID, lane, true
			}
			return items, listBlockMoveDatabaseLeftThere(app, job.ID, items)
		}
	}
	return nil, nil
}

// blockMoveDatabaseLeftThereQuery is blockMoveDatabaseInventoryQuery for the
// page a move went to. That page may have shown the database before the move,
// in a view linked to it, whose form is its own; and it may hold far more
// cells than the database, which are found by the database's rows, those
// back already too.
func blockMoveDatabaseLeftThereQuery(lane int) (string, error) {
	switch lane {
	case blockMoveDatabaseLaneCell:
		return `SELECT [[item]].[[rowid]] AS [[source_rowid]],[[item]].[[row_id]] AS [[entity_id]],
			[[item]].[[property_id]] AS [[secondary_id]],'' AS [[tertiary_id]],
			length([[item]].[[value]])+256 AS [[payload_bytes]]
			FROM {{leafen_database_rows}} [[row]]
			CROSS JOIN {{leafen_database_row_values}} [[item]] ON [[item]].[[row_id]]=[[row]].[[id]]
			WHERE [[row]].[[owner]]={:ownerId} AND [[row]].[[page_id]] IN ({:pageId},{:fromPageId})
				AND [[row]].[[data_source_id]]={:dataSourceId} AND [[item]].[[page_id]]={:pageId} AND [[item]].[[rowid]]>{:cursor} LIMIT {:limit}`, nil
	case blockMoveDatabaseLaneForm:
		return `SELECT [[item]].[[rowid]] AS [[source_rowid]],[[item]].[[id]] AS [[entity_id]],
			'' AS [[secondary_id]],'' AS [[tertiary_id]],0 AS [[payload_bytes]]
			FROM {{leafen_form_links}} [[item]]
			JOIN {{leafen_database_views}} [[view]] ON [[view]].[[id]]=[[item]].[[view_id]] AND [[view]].[[container_id]]=''
			WHERE [[item]].[[page_id]]={:pageId} AND [[item]].[[data_source_id]]={:dataSourceId}
				AND [[item]].[[rowid]]>{:cursor} ORDER BY [[item]].[[rowid]] LIMIT {:limit}`, nil
	}
	return blockMoveDatabaseInventoryQuery(lane)
}

// listBlockMoveDatabaseLeftThere adds what was found left to the move's list,
// as there: a number the list gave to one gone since is this one's now.
func listBlockMoveDatabaseLeftThere(app core.App, jobID string, items []storedBlockMoveDatabaseItem) error {
	encoded, err := json.Marshal(items)
	if err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_block_move_database_items}}
			([[job_id]],[[data_source_id]],[[lane]],[[source_rowid]],[[entity_id]],
			 [[secondary_id]],[[tertiary_id]],[[payload_bytes]],[[moved]],[[created_at]],[[updated_at]])
		SELECT {:jobId},json_extract([[item]].[[value]],'$.DataSourceID'),json_extract([[item]].[[value]],'$.Lane'),
			json_extract([[item]].[[value]],'$.SourceRowID'),json_extract([[item]].[[value]],'$.EntityID'),
			json_extract([[item]].[[value]],'$.SecondaryID'),json_extract([[item]].[[value]],'$.TertiaryID'),
			json_extract([[item]].[[value]],'$.PayloadBytes'),1,{:now},{:now}
		FROM json_each({:items}) [[item]] WHERE true
		ON CONFLICT ([[job_id]],[[lane]],[[source_rowid]]) DO UPDATE SET
			[[data_source_id]]=excluded.[[data_source_id]],[[entity_id]]=excluded.[[entity_id]],
			[[secondary_id]]=excluded.[[secondary_id]],[[tertiary_id]]=excluded.[[tertiary_id]],
			[[payload_bytes]]=excluded.[[payload_bytes]],[[moved]]=1,[[updated_at]]=excluded.[[updated_at]]
	`).Bind(dbx.Params{"jobId": jobID, "items": string(encoded), "now": now}).Execute()
	return err
}

// blockMoveDatabaseItemsThere are the listed ones of a lane that stand on a
// page as themselves: under their number, the same thing.
func blockMoveDatabaseItemsThere(
	app core.App, table, pageID string, items []storedBlockMoveDatabaseItem,
) ([]storedBlockMoveDatabaseItem, error) {
	if len(items) == 0 {
		return nil, nil
	}
	named, err := blockMoveDatabaseLaneNames(items[0].Lane)
	if err != nil {
		return nil, err
	}
	encoded, err := encodedBlockMoveDatabaseRowIDs(items)
	if err != nil {
		return nil, err
	}
	stored := []storedBlockMoveDatabaseItem{}
	if err := app.DB().NewQuery(fmt.Sprintf(`
		SELECT [[rowid]] AS [[source_rowid]],%s AS [[entity_id]],%s AS [[secondary_id]],%s AS [[tertiary_id]]
		FROM {{%s}} WHERE [[page_id]]={:pageId} AND [[rowid]] IN (SELECT [[value]] FROM json_each({:rowIds}))
	`, named[0], named[1], named[2], table)).Bind(dbx.Params{"pageId": pageID, "rowIds": encoded}).All(&stored); err != nil {
		return nil, err
	}
	there := map[int64]storedBlockMoveDatabaseItem{}
	for _, item := range stored {
		there[item.SourceRowID] = item
	}
	standing := make([]storedBlockMoveDatabaseItem, 0, len(items))
	for _, item := range items {
		if found, exists := there[item.SourceRowID]; exists &&
			found.EntityID == item.EntityID && found.SecondaryID == item.SecondaryID && found.TertiaryID == item.TertiaryID {
			standing = append(standing, item)
		}
	}
	return standing, nil
}

func encodedBlockMoveDatabaseRowIDs(items []storedBlockMoveDatabaseItem) (string, error) {
	rowIDs := make([]int64, len(items))
	for index := range items {
		rowIDs[index] = items[index].SourceRowID
	}
	encoded, err := json.Marshal(rowIDs)
	return string(encoded), err
}

// blockMoveDatabaseLaneNames is what names one thing of a lane, as the
// move's list keeps it (blockMoveDatabaseInventoryQuery).
func blockMoveDatabaseLaneNames(lane int) ([3]string, error) {
	const none = `''`
	switch lane {
	case blockMoveDatabaseLaneAllocator, blockMoveDatabaseLaneRelationTarget:
		return [3]string{"[[property_id]]", none, none}, nil
	case blockMoveDatabaseLaneSource, blockMoveDatabaseLaneView, blockMoveDatabaseLaneProperty, blockMoveDatabaseLaneRow,
		blockMoveDatabaseLaneDependencyEdge, blockMoveDatabaseLaneTemplate, blockMoveDatabaseLaneForm,
		blockMoveDatabaseLaneAutomationDefinition:
		return [3]string{"[[id]]", none, none}, nil
	case blockMoveDatabaseLaneCell:
		return [3]string{"[[row_id]]", "[[property_id]]", none}, nil
	case blockMoveDatabaseLaneDependencyBinding:
		return [3]string{"[[data_source_id]]", none, none}, nil
	case blockMoveDatabaseLaneRelationItem:
		return [3]string{"[[row_id]]", "[[property_id]]", "CAST([[ordinal]] AS TEXT)"}, nil
	case blockMoveDatabaseLaneViewReference:
		return [3]string{"[[view_id]]", "[[property_id]]", none}, nil
	case blockMoveDatabaseLaneFileReference:
		return [3]string{"[[owner_id]]", "[[property_id]]", "[[owner_kind]]"}, nil
	case blockMoveDatabaseLaneAutomationFrontier:
		return [3]string{"[[database_id]]", none, none}, nil
	}
	return [3]string{}, errBlockMoveConflict
}
