package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A relation limited to one page ("1개 페이지", its config's limit 1) holds
// one page on each of its sides: a side the change gives a
// page keeps the page just given in place of the one it held, and the page it
// lets go leaves it on its own side in the same change (a task added to a
// second sprint; within one database, a row picking r1 through a relation
// to its own database leaves r1 holding that row alone, r1 itself let go).
// A side the change only takes pages from, or gives
// a page it holds already, keeps what it holds.

// databaseRelationLimit is the number of pages a relation takes, 0 for any.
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

// keepGraphRowRelationLimits keeps each relation a change writes to its
// limit on the row it writes, as on its other side: the page given last in
// place of those it held. Every write comes through here — the screen's, an
// agent's, the API's, an import's —: kept only on the other side and in the
// screen's cell, an agent's two pages in a relation limited to one both
// went in, and its rollup added both (2026-11-29).
func keepGraphRowRelationLimits(
	app core.App, ownerID string, operations []graphOperation, properties map[string]databaseRelationPairProperty,
) error {
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		row := operation.Row
		for _, propertyID := range workspaceExportSortedKeys(row.Values) {
			value := row.Values[propertyID]
			property, known := properties[propertyID]
			next := []string{}
			if !known || value.Type != graphValueTypeRelation || databaseRelationLimit(property.Config) != 1 ||
				graphRowValueIsCleared(value.Value) || json.Unmarshal(value.Value, &next) != nil || len(next) <= 1 {
				continue
			}
			current, err := loadDatabaseRelationPairTargets(app, ownerID, row.ID, propertyID)
			if err != nil {
				return err
			}
			// Pages it held already stay as they are, as with a limit set after them.
			kept, _ := keepDatabaseRelationLimit(current, next, 1)
			if len(kept) == len(next) {
				continue
			}
			encoded, err := json.Marshal(kept)
			if err != nil {
				return err
			}
			value.Value = encoded
			row.Values[propertyID] = value
		}
	}
	return nil
}
