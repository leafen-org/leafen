package app

import (
	"database/sql"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// loadStoredNotionDatabaseRowPageProperties is a row's database's properties,
// each with the row's value, a cell its property's change of type hasn't
// reached as the new type makes it (databaseCellsAhead).
func loadStoredNotionDatabaseRowPageProperties(
	app core.App,
	authority databaseRowPageAuthority,
) ([]storedNotionDatabaseRowPageProperty, error) {
	// Read before the cells as they are kept: one whose turn comes between
	// the two is kept as the turn left it.
	ahead, err := databaseCellsAhead(app, []string{authority.ContainerPageID}, []string{authority.RowID})
	if err != nil {
		return nil, err
	}
	params := dbx.Params{
		"rowId": authority.RowID, "ownerId": authority.OwnerID,
		"workspaceId": authority.WorkspaceID, "pageId": authority.ContainerPageID,
		"dataSourceId": authority.DataSourceID, "limit": maxDatabaseQueryProperties + 1,
	}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return nil, err
	}
	rows := []storedNotionDatabaseRowPageProperty{}
	err = app.DB().NewQuery(`
		SELECT [[property]].[[id]], [[property]].[[type]], [[property]].[[name]],
			[[property]].[[config]],
			[[value]].[[type]] AS [[value_type]], [[value]].[[value]], [[value]].[[spans]]
		FROM {{leafen_database_properties}} AS [[property]]
		LEFT JOIN {{leafen_database_row_values}} AS [[value]]
			ON [[value]].[[row_id]]={:rowId}
			AND [[value]].[[property_id]]=[[property]].[[id]]
			AND [[value]].[[owner]]=[[property]].[[owner]]
			AND [[value]].[[workspace_id]]=[[property]].[[workspace_id]]
			AND [[value]].[[page_id]] IN (` + pages + `)
		WHERE [[property]].[[owner]]={:ownerId}
			AND [[property]].[[workspace_id]]={:workspaceId}
			AND [[property]].[[page_id]] IN (` + pages + `)
			AND [[property]].[[data_source_id]]={:dataSourceId}
			AND ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + `
		ORDER BY [[property]].[[position]], [[property]].[[id]]
		LIMIT {:limit}
	`).Bind(params).All(&rows)
	if err != nil {
		return nil, err
	}
	for index := range rows {
		if cell, converting := ahead[databaseCellKey{authority.RowID, rows[index].ID}]; converting {
			spans, err := storedDatabaseSpans(cell.Spans)
			if err != nil {
				return nil, err
			}
			holds := cell.Type != ""
			rows[index].ValueType = sql.NullString{String: cell.Type, Valid: holds}
			rows[index].Value = sql.NullString{String: string(cell.Value), Valid: holds}
			rows[index].Spans = sql.NullString{String: spans, Valid: holds}
		}
	}
	return storedNotionDatabaseRowPagePropertiesRead(app, authority, rows)
}
