package app

import (
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row moved to another database keeps the relations its new database has
// nowhere to hold, and has them again when it moves back: a row's one-way
// relation to another database and to its own, and its two-way relation
// within its own, are gone from the row in the other database and back as
// they were when it returns, while its text, select, date and number go
// with it by name and come back as written there. A one-way relation's value waits
// with the row's page for the database it left, as a database page's values
// wait while it is a page (database_row_kept_values.go), and the row takes it
// again when it goes back into that database. A two-way relation needs none:
// its other side keeps naming the row, hidden while it is away
// (database_relation_moved_targets.go), and gives it back
// (database_row_page_move_relations.go). Neither is a value the move drops,
// so the mover is not asked to let them go. What else the new database can't
// hold — a status it has no option for, a relation paired with itself, whose
// other side gives nothing back, and the row's place: the item it was under,
// what blocked it and what it blocked — is named to the mover as left behind,
// and waits the same way for the row to go back, as undoing the move takes it:
// the row is under its item again and its dependencies are drawn again, each
// to the rows still there.

// goesWithTree reports a relation that leaves nothing behind, as the row's
// sub-items move with it under their own: its Sub-items, and the Parent item
// of a sub-item under the row moved (root).
func (result *databaseRowPageMoveValues) goesWithTree(
	app core.App, sourceDataSourceID string, source databaseRowPageProperty, root bool,
) (bool, error) {
	if source.Type != graphValueTypeRelation {
		return false, nil
	}
	if result.place == nil {
		place, err := databaseRowPlaceRelations(app, sourceDataSourceID)
		if err != nil {
			return false, err
		}
		result.place = place
	}
	said := result.place[source.ID]
	return said == databaseRowPlaceSubitems || said == databaseRowPlaceParent && !root, nil
}

// keepsMovedRelation reports whether the move keeps the relation source's
// value for its row's return rather than dropping it, and keeps it when its
// row keeps it: a one-way relation's waits for the row, a two-way one's other
// side gives it back. The relations a row's place makes — its parent, its
// dependencies — end with the move and are named as left behind.
func (result *databaseRowPageMoveValues) keepsMovedRelation(
	rowID string, source databaseRowPageProperty, sourceDataSourceID string, cell storedGraphRowValue,
) bool {
	config := map[string]any{}
	if source.Type != graphValueTypeRelation || json.Unmarshal([]byte(source.Config), &config) != nil {
		return false
	}
	if _, placed := result.place[source.ID]; placed {
		return false
	}
	pair := databaseRelationPairOf(source.ID, sourceDataSourceID, graphValueTypeRelation, config)
	if pair == nil {
		result.keepForReturn(rowID, cell)
		return true
	}
	return !pair.selfPaired(source.ID)
}

// keepForReturn keeps the cell for the row's return to the database it leaves.
func (result *databaseRowPageMoveValues) keepForReturn(rowID string, cell storedGraphRowValue) {
	if result.Kept == nil {
		result.Kept = map[string][]storedGraphRowValue{}
	}
	result.Kept[rowID] = append(result.Kept[rowID], cell)
}

// takeBack gives a row entering the database targetDataSourceID with the rows
// entering (the row moved, root, and its sub-items) the values it kept when it left
// that database, those its properties still hold, but where the move carries a
// value of its own. Its place is the one it had, as far as the rows it names
// are there or enter with it; a sub-item stays under the item it comes with.
// A relation carried from a database where the row couldn't name itself names
// it again.
func (result *databaseRowPageMoveValues) takeBack(
	app core.App, rowID, root, targetDataSourceID, targetPageID string, entering []string, values map[string]graphRowValue,
) error {
	kept, err := databaseRowPageKeptValues(app, rowID, targetDataSourceID, targetPageID)
	if err != nil || len(kept) == 0 {
		return err
	}
	if result.targetPlace == nil {
		if result.targetPlace, err = databaseRowPlaceRelations(app, targetDataSourceID); err != nil {
			return err
		}
	}
	for propertyID, value := range kept {
		held, carried := values[propertyID]
		said, placed := result.targetPlace[propertyID]
		switch {
		case !carried && !placed:
			values[propertyID] = value
		case !carried && (said == databaseRowPlaceLink || said == databaseRowPlaceParent && rowID == root):
			there, err := databaseRowsStillThere(app, targetDataSourceID, graphRelationRowIDs(value.Value), entering)
			if err != nil {
				return err
			}
			if len(there) == 0 {
				continue
			}
			if value.Value, err = json.Marshal(there); err != nil {
				return err
			}
			values[propertyID] = value
		case carried && value.Type == graphValueTypeRelation && slices.Contains(graphRelationRowIDs(value.Value), rowID):
			named := graphRelationRowIDs(held.Value)
			if slices.Contains(named, rowID) {
				continue
			}
			if held.Value, err = json.Marshal(append(named, rowID)); err != nil {
				return err
			}
			values[propertyID] = held
		}
	}
	return nil
}

// databaseRowsStillThere are those of the rows named that the data source
// holds out of the trash, or that enter it, in their order.
func databaseRowsStillThere(app core.App, dataSourceID string, named, entering []string) ([]string, error) {
	encoded, err := json.Marshal(named)
	if err != nil {
		return nil, err
	}
	held := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]] FROM {{leafen_database_rows}} AS [[row]]
		WHERE [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:named})) AND [[row]].[[data_source_id]] = {:sourceId}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} AS [[trash]] WHERE [[trash]].[[row_id]] = [[row]].[[id]])
	`).Bind(dbx.Params{"named": string(encoded), "sourceId": dataSourceID}).Column(&held); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(named), func(id string) bool {
		return !slices.Contains(held, id) && !slices.Contains(entering, id)
	}), nil
}

// keepDatabaseRowPageMoveValues, as the moved rows leave leavingDataSourceID
// for targetDataSourceID, keeps for each the cells kept names for its return
// in place of those it kept from that database before, and forgets those it
// kept from the database it enters, which are its values again.
func keepDatabaseRowPageMoveValues(
	app core.App, rowIDs []string, kept map[string][]storedGraphRowValue, leavingDataSourceID, targetDataSourceID string,
) error {
	now := time.Now().UTC().UnixMilli()
	forgotten := []string{}
	for _, rowID := range rowIDs {
		replaced, err := forgetDatabaseRowKeptValues(app, `[[page_id]] = {:rowId} AND [[data_source_id]] IN ({:leaving}, {:entering})`,
			dbx.Params{"rowId": rowID, "leaving": leavingDataSourceID, "entering": targetDataSourceID})
		if err != nil {
			return err
		}
		forgotten = append(forgotten, replaced...)
		for _, cell := range kept[rowID] {
			if _, err := app.DB().NewQuery(`
				INSERT INTO {{leafen_database_row_kept_values}}
					([[page_id]], [[data_source_id]], [[property_id]], [[type]], [[value]], [[spans]], [[kept]])
				VALUES ({:rowId}, {:sourceId}, {:propertyId}, {:type}, {:value}, {:spans}, {:now})
				ON CONFLICT ([[page_id]], [[property_id]]) DO UPDATE SET [[data_source_id]] = excluded.[[data_source_id]],
					[[type]] = excluded.[[type]], [[value]] = excluded.[[value]], [[spans]] = excluded.[[spans]], [[kept]] = excluded.[[kept]]
			`).Bind(dbx.Params{
				"rowId": rowID, "sourceId": leavingDataSourceID, "propertyId": cell.PropertyID,
				"type": cell.Type, "value": cell.Value, "spans": cell.Spans, "now": now,
			}).Execute(); err != nil {
				return err
			}
		}
	}
	if err := moveHeldCells(app, rowIDs, leavingDataSourceID, targetDataSourceID); err != nil {
		return err
	}
	return releaseDatabaseRowKeptFiles(app, forgotten)
}
