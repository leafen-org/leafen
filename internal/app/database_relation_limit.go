package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A relation limited to one page ("1개 페이지", its config's limit 1) holds
// one page on each of its sides: a side the change gives a
// page keeps the page just given in place of the one it held, and the page it
// lets go leaves it on its own side in the same change (a task added to a
// second sprint; within one database, a row picking r1 through a relation
// to its own database leaves r1 holding that row alone, r1 itself let go).
// A side the change only takes pages from, or gives
// a page it holds already, keeps what it holds. A person property limited to
// one person keeps the same rule on its one side.

// databaseRelationLimit is the number of pages a relation takes, or of people a person property, 0 for any.
func databaseRelationLimit(config map[string]any) int {
	limit, _ := config["limit"].(float64)
	if limit < 1 {
		return 0
	}
	return int(limit)
}

// keepDatabaseRelationLimit returns the value next, which current became by
// the change, kept to a limit of one page: the page given last that it holds,
// and the pages it let go.
func keepDatabaseRelationLimit(current, next []string, limit int) ([]string, []string) {
	if limit != 1 || len(next) <= 1 {
		return next, nil
	}
	added, _ := databaseRelationPairDiff(current, next)
	if len(added) == 0 {
		return next, nil
	}
	keep := added[len(added)-1]
	return []string{keep}, slices.DeleteFunc(slices.Clone(next), func(id string) bool { return id == keep })
}

// keepGraphRowLimits keeps each value a change writes to its column's limit
// on the row it writes — a relation's of one page, as on its other side, and a
// person property's of one person ("1명") —: the page or person given last in
// place of those it held. It returns how many values it cut, which the
// writer's screen reads again. Every write comes through here — the screen's,
// a paste or a fill, an agent's, the API's, a CSV's —: kept only on the other
// side and in the screen's cell, an agent's two pages in a relation limited to
// one both went in, and its rollup added both (2026-11-29), and three people
// pasted into a column for one all did (2026-12-27). A value an undo gives
// back (Restored) is the row's own from before, whole: cut, a ⌘Z over two
// people held from before the limit was set brought back one.
func keepGraphRowLimits(app core.App, ownerID string, operations []graphOperation) (int, error) {
	type rowValue struct {
		row        *graphDatabaseRow
		propertyID string
	}
	several, restored := map[string]struct{}{}, map[rowValue]bool{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		for propertyID, value := range operation.Row.Values {
			if value.Restored {
				// Said of this write alone, not kept with the value.
				value.Restored = false
				operation.Row.Values[propertyID] = value
				restored[rowValue{operation.Row, propertyID}] = true
			} else if len(graphRowLimitedIDs(value)) > 1 {
				several[propertyID] = struct{}{}
			}
		}
	}
	if len(several) == 0 {
		return 0, nil
	}
	properties, err := loadDatabasePropertiesAsWritten(app, ownerID, workspaceExportSortedKeys(several), operations)
	if err != nil {
		return 0, err
	}
	cut := 0
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		row := operation.Row
		for _, propertyID := range workspaceExportSortedKeys(row.Values) {
			value := row.Values[propertyID]
			next := graphRowLimitedIDs(value)
			if property := properties[propertyID]; len(next) <= 1 || restored[rowValue{row, propertyID}] || property.Type != value.Type || databaseRelationLimit(property.Config) != 1 {
				continue
			}
			current, err := loadGraphRowLimitedIDs(app, ownerID, row.ID, propertyID, value.Type)
			if err != nil {
				return 0, err
			}
			// Those it held already stay as they are, as with a limit set after them.
			kept, _ := keepDatabaseRelationLimit(current, next, 1)
			if len(kept) == len(next) {
				continue
			}
			if value.Value, err = json.Marshal(kept); err != nil {
				return 0, err
			}
			row.Values[propertyID] = value
			cut++
		}
	}
	return cut, nil
}

// graphRowLimitedIDs are the pages or people a value of a kind a column may
// limit names, none for any other.
func graphRowLimitedIDs(value graphRowValue) []string {
	if value.Type != graphValueTypeRelation && value.Type != graphValueTypePerson || graphRowValueIsCleared(value.Value) {
		return nil
	}
	return storedPersonIDs(string(value.Value))
}

// loadGraphRowLimitedIDs loads those a row holds in the property now.
func loadGraphRowLimitedIDs(app core.App, ownerID, rowID, propertyID, valueType string) ([]string, error) {
	if valueType == graphValueTypeRelation {
		return loadDatabaseRelationPairTargets(app, ownerID, rowID, propertyID)
	}
	stored := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[value]] FROM {{leafen_database_row_values}}
		WHERE +[[owner]] = {:owner} AND [[row_id]] = {:rowId} AND [[property_id]] = {:propertyId} AND [[type]] = {:type}
	`).Bind(dbx.Params{"owner": ownerID, "rowId": rowID, "propertyId": propertyID, "type": valueType}).Column(&stored); err != nil || len(stored) == 0 {
		return nil, err
	}
	return storedPersonIDs(stored[0]), nil
}
