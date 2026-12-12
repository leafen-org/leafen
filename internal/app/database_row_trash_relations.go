package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A relation keeps the rows in trash it names. Reads leave them out, and a
// write whose writer's
// reads leave them out keeps them, so restoring a row brings its relations
// back. So it does the rows on a page deleted for good in its 30 days, and
// reads leave out the rows deleted for good (database_relation_gone_targets.go),
// and the rows moved to another database while they are there
// (database_relation_moved_targets.go). An agent's notion-fetch names a row
// in the trash, as the MCP fetch names a trashed related page, so its
// update that leaves one out takes it out: an agent that emptied a
// relation, or gave it another row, read the trashed row it had left out
// still there, and only restoring it, taking it out and trashing it again
// removed it (2026-12-03).

// hideTrashedRelationTargets removes from the relation cells a client reads
// the rows in trash, the rows deleted for good and the rows now in another
// data source than the relation's.
func hideTrashedRelationTargets(app core.App, values []storedGraphRowValue) error {
	ids, properties := map[string]struct{}{}, map[string]struct{}{}
	for _, value := range values {
		if value.Type != graphValueTypeRelation {
			continue
		}
		properties[value.PropertyID] = struct{}{}
		for _, id := range graphRelationRowIDs(json.RawMessage(value.Value)) {
			ids[id] = struct{}{}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	trashed, gone, err := relationTargetsOutOfSight(app, workspaceExportSortedKeys(ids))
	if err != nil {
		return err
	}
	for id := range gone {
		trashed[id] = struct{}{}
	}
	elsewhere := newRelationRowsElsewhere(app)
	if err := elsewhere.prime(workspaceExportSortedKeys(properties), workspaceExportSortedKeys(ids)); err != nil {
		return err
	}
	for index, value := range values {
		if value.Type != graphValueTypeRelation {
			continue
		}
		named := graphRelationRowIDs(json.RawMessage(value.Value))
		kept := []string{}
		for _, id := range named {
			if _, inTrash := trashed[id]; inTrash {
				continue
			}
			if away, err := elsewhere.away(value.PropertyID, id); err != nil {
				return err
			} else if !away {
				kept = append(kept, id)
			}
		}
		if len(kept) == len(named) {
			continue
		}
		encoded, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		values[index].Value = string(encoded)
	}
	return nil
}

// keepTrashedRelationTargets adds back to each written relation cell the rows
// in trash, or on a page deleted for good in its 30 days, that its stored
// cell names, which the writer could not see. A writer whose reads named the
// rows in trash (shown) gets back only those on a page deleted for good: one
// in trash it can't open, its read left out too, and the writer's own rule
// keeps it (keepClosedRelationTargets).
func keepTrashedRelationTargets(app core.App, operations []graphOperation, shown bool) error {
	rowIDs := map[string]struct{}{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		for _, value := range operation.Row.Values {
			if value.Type == graphValueTypeRelation {
				rowIDs[operation.Row.ID] = struct{}{}
				break
			}
		}
	}
	if len(rowIDs) == 0 {
		return nil
	}
	encodedRows, err := json.Marshal(workspaceExportSortedKeys(rowIDs))
	if err != nil {
		return err
	}
	stored := []storedGraphRowValue{}
	if err := app.DB().NewQuery(`
		SELECT [[row_id]], [[property_id]], [[type]], [[value]] FROM {{leafen_database_row_values}}
		WHERE [[type]] = 'relation' AND [[row_id]] IN (SELECT [[value]] FROM json_each({:rowIds}))
	`).Bind(dbx.Params{"rowIds": string(encodedRows)}).All(&stored); err != nil || len(stored) == 0 {
		return err
	}
	storedCells := map[[2]string][]string{}
	ids := map[string]struct{}{}
	for _, cell := range stored {
		targets := graphRelationRowIDs(json.RawMessage(cell.Value))
		storedCells[[2]string{cell.RowID, cell.PropertyID}] = targets
		for _, id := range targets {
			ids[id] = struct{}{}
		}
	}
	trashed, _, err := relationTargetsOutOfSight(app, workspaceExportSortedKeys(ids))
	if err != nil {
		return err
	}
	if shown {
		seen, err := trashedDatabaseRowIDs(app, workspaceExportSortedKeys(trashed))
		if err != nil {
			return err
		}
		for id := range seen {
			delete(trashed, id)
		}
		if len(trashed) == 0 {
			return nil
		}
	}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		for propertyID, value := range operation.Row.Values {
			targets, found := storedCells[[2]string{operation.Row.ID, propertyID}]
			if !found || value.Type != graphValueTypeRelation {
				continue
			}
			next := []string{}
			if !graphRowValueIsCleared(value.Value) {
				next = graphRelationRowIDs(value.Value)
			}
			present := map[string]struct{}{}
			for _, id := range next {
				present[id] = struct{}{}
			}
			changed := false
			for _, id := range targets {
				_, inTrash := trashed[id]
				if _, kept := present[id]; inTrash && !kept {
					next = append(next, id)
					present[id] = struct{}{}
					changed = true
				}
			}
			if !changed {
				continue
			}
			encoded, err := json.Marshal(next)
			if err != nil {
				return err
			}
			operation.Row.Values[propertyID] = graphRowValue{Type: graphValueTypeRelation, Value: encoded}
		}
	}
	return nil
}
