package app

import (
	"encoding/json"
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
// so the mover is not asked to let them go; a relation paired with itself
// still is, as its other side gives nothing back.

// keepsMovedRelation reports whether the move keeps the relation source's
// value for its row's return rather than dropping it, and keeps it when its
// row keeps it: a one-way relation's waits for the row, a two-way one's other
// side gives it back. The relations a row's place makes — its parent and
// sub-items, its dependencies — end with the move and are dropped.
func (result *databaseRowPageMoveValues) keepsMovedRelation(
	app core.App, sourceDataSourceID, rowID string, source databaseRowPageProperty, cell storedGraphRowValue,
) bool {
	config := map[string]any{}
	if source.Type != graphValueTypeRelation || json.Unmarshal([]byte(source.Config), &config) != nil {
		return false
	}
	if result.place == nil {
		place, err := databaseRowPlaceRelations(app, sourceDataSourceID)
		// dropped read: unread, the relation is dropped as the mover agrees, as before the move kept any
		if err != nil {
			return false
		}
		result.place = place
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

// takeBack gives a row entering the database targetDataSourceID the values it
// kept when it left that database, those its properties still hold, but
// where the move carries a value of its own.
func (result *databaseRowPageMoveValues) takeBack(
	app core.App, rowID, targetDataSourceID, targetPageID string, values map[string]graphRowValue,
) error {
	kept, err := databaseRowPageKeptValues(app, rowID, targetDataSourceID, targetPageID)
	if err != nil {
		return err
	}
	for propertyID, value := range kept {
		if _, carried := values[propertyID]; !carried {
			values[propertyID] = value
		}
	}
	return nil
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
	return releaseDatabaseRowKeptFiles(app, forgotten)
}
