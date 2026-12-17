package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version's relations name to its reader the rows its cells would name
// now: a row in the trash, deleted for good or moved to another database is
// left out of what a version's preview reads, as the page's and the table's
// reads leave it out (database_row_trash_relations.go), whether it was in
// the trash at the version's time or went there after, and a row back from
// the trash since shows again. The version itself keeps them: a restore
// takes
// the value back whole, and a row in the trash shows again once it is back
// (page_history_revert_relations.go). Its rollups are worked out after,
// from the rows left. The rows left out of the page's own relations are
// named apart (relationRowsOutOfSight), by ID alone: an update that gained or
// lost only such a row still shows its relation changed, as "비어 있음" or
// its name alone (pageUpdateRelation).

// hidePageHistoryRelationTargetsOutOfSight leaves out of a version's
// relation values, its page's own and its databases' rows', the rows no one
// sees now.
func hidePageHistoryRelationTargetsOutOfSight(app core.App, response *pageHistorySnapshotResponse) error {
	type cellPlace struct {
		cells      map[string]pageHistoryRowValue
		propertyID string
	}
	stored := []storedGraphRowValue{}
	places := []cellPlace{}
	collect := func(rowID string, cells map[string]pageHistoryRowValue) {
		for propertyID, value := range cells {
			if value.Type != graphValueTypeRelation {
				continue
			}
			stored = append(stored, storedGraphRowValue{
				RowID: rowID, PropertyID: propertyID, Type: value.Type, Value: string(value.Value),
			})
			places = append(places, cellPlace{cells: cells, propertyID: propertyID})
		}
	}
	collect(response.PageID, response.Values)
	own := len(stored)
	for _, database := range response.databaseTables() {
		for _, row := range database.Rows {
			collect(row.ID, row.Values)
		}
	}
	if len(stored) == 0 {
		return nil
	}
	if err := hideTrashedRelationTargets(app, stored); err != nil {
		return err
	}
	for index, place := range places {
		cell := place.cells[place.propertyID]
		if index < own {
			if gone := relationIDsLeftOut(cell.Value, stored[index].Value); len(gone) > 0 {
				if response.RelationRowsOutOfSight == nil {
					response.RelationRowsOutOfSight = map[string][]string{}
				}
				response.RelationRowsOutOfSight[place.propertyID] = gone
			}
		}
		cell.Value = json.RawMessage(stored[index].Value)
		place.cells[place.propertyID] = cell
	}
	return nil
}

// relationIDsLeftOut are the rows a relation value named that its value as
// read leaves out.
func relationIDsLeftOut(named json.RawMessage, read string) []string {
	before, after := []string{}, []string{}
	if json.Unmarshal(named, &before) != nil || json.Unmarshal([]byte(read), &after) != nil {
		return nil
	}
	kept := make(map[string]bool, len(after))
	for _, id := range after {
		kept[id] = true
	}
	gone := []string{}
	for _, id := range before {
		if !kept[id] {
			gone = append(gone, id)
		}
	}
	return gone
}
