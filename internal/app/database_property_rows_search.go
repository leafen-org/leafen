package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Search keeps a database item's entry with its values, leaving out those of
// a property in Deleted properties and those a property's rule covers
// (buildSearchRowProjection). So once a property goes there or comes back,
// takes its first rule or loses its last, or changes how its values read, the
// entries of the items holding a value of it are made again; and once its
// values themselves go, deleted at once for good or by a type that takes none
// of them, those of the items that held them. Deleting one used to leave its
// values in search, quoted, until each item changed for something else.

// markDatabasePropertyRowsSearchDirty has search make the entries of the
// items holding a value of the properties again; one whose type search keeps
// nothing of has none.
func markDatabasePropertyRowsSearchDirty(app core.App, propertyIDs ...string) error {
	if len(propertyIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(propertyIDs)
	if err != nil {
		return err
	}
	types, err := json.Marshal(databaseRowSearchTypes)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(databasePropertyRowsSearchDirtySQL(`json_each({:properties}) AS [[named]]
		CROSS JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]] = [[named]].[[value]]`)).
		Bind(dbx.Params{"properties": string(encoded), "types": string(types), "now": time.Now().UnixMilli()}).Execute(); err != nil {
		return err
	}
	wakeWorkspaceSearchIndexer(app)
	return nil
}

// markDatabaseCellRowsSearchDirty has search make the entries of the items
// whose values of a property were just deleted again: one in Deleted
// properties was in none of them.
func markDatabaseCellRowsSearchDirty(app core.App, propertyID string, cells []databaseMutationCell) error {
	property := struct {
		WorkspaceID string `db:"workspace_id"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[property]].[[workspace_id]] FROM {{leafen_database_properties}} AS [[property]]
		WHERE [[property]].[[id]] = {:property} AND ` + databasePropertyNotTrashedSQL("[[property]].[[id]]")).
		Bind(dbx.Params{"property": propertyID}).One(&property)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	targets := make([]searchDirtyTarget, 0, len(cells))
	for _, cell := range cells {
		targets = append(targets, searchDirtyTarget{PageID: cell.RowID, WorkspaceID: property.WorkspaceID})
	}
	return markSearchDirtyTargetsAlone(context.Background(), app, targets)
}

// databasePropertyRowsSearchDirtySQL queues for the index the items holding a
// value of the properties from names as [[property]]; an import's still coming
// in are indexed as it ends.
func databasePropertyRowsSearchDirtySQL(from string) string {
	return `
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT DISTINCT [[cell]].[[row_id]], [[cell]].[[workspace_id]], 1, {:now} FROM ` + from + `
		CROSS JOIN {{leafen_database_row_values}} AS [[cell]] ON [[cell]].[[owner]] = [[property]].[[owner]]
			AND [[cell]].[[page_id]] = [[property]].[[page_id]] AND [[cell]].[[property_id]] = [[property]].[[id]]
			AND [[cell]].[[value]] NOT IN ` + databaseEmptyCellValuesSQL + `
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[cell]].[[row_id]] AND [[page]].[[notion_import_staging]] = 0
		WHERE [[property]].[[type]] IN (SELECT [[value]] FROM json_each({:types}))
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]`
}
