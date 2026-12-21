package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A pair's existing links reach a side in turns: the other property made or
// linked again takes what this one holds, and a property made a relation
// again takes what the other side holds too
// (database_property_conversion_other_side.go).

// otherWay is the same pair's work on its first side, from its second.
func (payload databaseRelationPairPayload) otherWay() databaseRelationPairPayload {
	return databaseRelationPairPayload{
		SourceDataSourceID: payload.TargetDataSourceID, PropertyID: payload.PairPropertyID,
		TargetDataSourceID: payload.SourceDataSourceID, PairPropertyID: payload.PropertyID,
		RowsBy: payload.RowsBy,
	}
}

// letGoDatabaseRelationPairTaken has each row its other side keeps to one
// page leave the pages it let go (taken), as their own lists, in the same
// turns.
func (p *pocketBaseYgoPersistence) letGoDatabaseRelationPairTaken(
	txApp core.App, work storedDatabaseRelationPairWork, payload databaseRelationPairPayload, origin string, taken map[string][]string,
) error {
	if len(taken) == 0 {
		return nil
	}
	reverse := payload.otherWay()
	for _, rowID := range workspaceExportSortedKeys(taken) {
		reverse.Links = append(reverse.Links, databaseRelationPairLink{RowID: rowID, Remove: taken[rowID]})
	}
	return admitDatabaseRelationPairWork(txApp, work.OwnerID, work.WorkspaceID, work.ActorID, origin,
		[]databaseRelationPairWork{{Kind: databaseRelationPairLinks, Payload: reverse}})
}

// databaseRelationPairBackfillOperations gives a window of target rows the
// source rows that already relate to them; the returned cursor continues it.
// Each side names the other, as either may have been left meanwhile. taken is
// databaseRelationPairRowOperationsTaking's.
func databaseRelationPairBackfillOperations(
	app core.App, ownerID string, payload databaseRelationPairPayload, taken map[string][]string,
) ([]graphOperation, string, error) {
	for _, way := range []databaseRelationPairPayload{payload, payload.otherWay()} {
		if named, err := databaseRelationPairNamesBack(app, ownerID, way); err != nil || !named {
			return nil, "", err
		}
	}
	rows := []struct {
		TargetID string `db:"target_row_id"`
		Sources  string `db:"sources"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[items]].[[target_row_id]], json_group_array([[items]].[[row_id]]) AS [[sources]]
		FROM {{leafen_database_relation_items}} AS [[items]]
		WHERE [[items]].[[owner]]={:owner} AND [[items]].[[property_id]]={:property}
			AND [[items]].[[target_row_id]]>{:cursor}
		GROUP BY [[items]].[[target_row_id]] ORDER BY [[items]].[[target_row_id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"owner": ownerID, "property": payload.PropertyID, "cursor": payload.Cursor,
		"limit": databaseRelationPairBackfillRows,
	}).All(&rows)
	if err != nil {
		return nil, "", err
	}
	changes := map[string][2][]string{}
	for _, row := range rows {
		sources := []string{}
		if err := json.Unmarshal([]byte(row.Sources), &sources); err != nil {
			return nil, "", err
		}
		changes[row.TargetID] = [2][]string{sources, nil}
	}
	operations, err := databaseRelationPairRowOperationsTaking(app, ownerID, payload, changes, taken)
	next := ""
	if len(rows) == databaseRelationPairBackfillRows {
		next = rows[len(rows)-1].TargetID
	}
	return operations, next, err
}
