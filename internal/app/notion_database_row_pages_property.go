package app

import (
	"database/sql"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// One property of many rows of one data source — the related pages a rollup
// shows the values of — is read as each row's own read reads it
// (loadNotionDatabaseRowPagePropertyWith), but with the data source's
// properties, their public IDs and its access rules read once and the rows'
// values in one statement: read row by row, they were read again for each
// of a thousand related rows (2026-11-29).

// projectNotionRowPagePropertyOf is the property propertyID names among a
// row page's stored properties rows, as the reader reads it there: a
// formula or rollup computed through contexts, any other as stored, under
// the access rules access reads for the row; false where the row has none
// the reader sees.
func projectNotionRowPagePropertyOf(
	app core.App,
	authorization notionDatabaseRowPageAuthorization,
	rows []storedNotionDatabaseRowPageProperty,
	propertyID string,
	fileIssuer *notionBlockFileCapabilityIssuer,
	contexts *databaseQueryContextMemo,
	access func() (*notionRowPropertyAccess, error),
) (notionDatabaseRowPageProjectedProperty, bool, error) {
	// The property is named by its ID — Leafen's, or its public one as the
	// schema gives it or decoded — or by its name, as Notion's endpoint takes
	// it (seen 2026-11-09).
	wanted, wantedType, key := "", "", notionPropertyIDKey(propertyID)
	for _, row := range rows {
		if row.ID == propertyID || notionPropertyIDKey(row.PublicID) == key {
			wanted, wantedType = row.ID, row.Type
			break
		}
	}
	for _, row := range rows {
		if wanted == "" && row.Name == propertyID {
			wanted, wantedType = row.ID, row.Type
		}
	}
	if wanted == "" {
		return notionDatabaseRowPageProjectedProperty{}, false, nil
	}
	var err error
	computed := map[string]databaseComputedValue{}
	if wantedType == graphValueTypeFormula || wantedType == graphValueTypeRollup {
		computed, err = loadNotionDatabaseRowPageComputedValuesWith(
			app, authorization.Identity, authorization.Authority, rows, contexts,
		)
		if err != nil {
			return notionDatabaseRowPageProjectedProperty{}, false, err
		}
	}
	rules, err := access()
	if err != nil {
		return notionDatabaseRowPageProjectedProperty{}, false, err
	}
	gone, empty, err := rules.redact(rows, computed)
	if err != nil {
		return notionDatabaseRowPageProjectedProperty{}, false, err
	}
	for _, row := range rows {
		if row.ID != wanted {
			continue
		}
		if !notionDatabaseRowPagePropertyVisible(row.Type) || gone[row.ID] {
			return notionDatabaseRowPageProjectedProperty{}, false, nil
		}
		property, err := projectNotionRowProperty(
			app, authorization, row, computed, fileIssuer, empty[row.ID],
		)
		return property, err == nil, err
	}
	return notionDatabaseRowPageProjectedProperty{}, false, nil
}

// notionRowPagesSource is the data source rows are read from, for one reader.
type notionRowPagesSource struct {
	principalID, ownerID, workspaceID, pageID, dataSourceID string
}

// loadNotionDatabaseRowPagesPropertyWith is, for each of targets, what
// loadNotionDatabaseRowPagePropertyWith gives for it: the property as the
// row reads it, or nil where the row has none the reader sees.
func loadNotionDatabaseRowPagesPropertyWith(
	app core.App,
	targets []notionDatabaseRowPageAuthorization,
	propertyID string,
	fileIssuer *notionBlockFileCapabilityIssuer,
	contexts *databaseQueryContextMemo,
) ([]*notionDatabaseRowPageProjectedProperty, error) {
	shown := make([]*notionDatabaseRowPageProjectedProperty, len(targets))
	sources, order := map[notionRowPagesSource][]int{}, []notionRowPagesSource{}
	for index, target := range targets {
		// A template holds its own values (withDatabaseTemplateValues).
		if target.Authority.Template {
			projected, found, err := loadNotionDatabaseRowPagePropertyWith(app, target, propertyID, fileIssuer, contexts)
			if err != nil {
				return nil, err
			}
			if found {
				shown[index] = &projected
			}
			continue
		}
		source := notionRowPagesSource{
			principalID: target.Identity.PrincipalID, ownerID: target.Authority.OwnerID,
			workspaceID: target.Authority.WorkspaceID, pageID: target.Authority.ContainerPageID,
			dataSourceID: target.Authority.DataSourceID,
		}
		if _, known := sources[source]; !known {
			order = append(order, source)
		}
		sources[source] = append(sources[source], index)
	}
	for _, source := range order {
		indexes := sources[source]
		first := targets[indexes[0]].Authority
		definitions, err := loadStoredNotionDatabasePropertyDefinitions(app, first)
		if err != nil {
			return nil, err
		}
		rowIDs := make([]string, len(indexes))
		for at, index := range indexes {
			rowIDs[at] = targets[index].Authority.RowID
		}
		values, err := loadStoredNotionDatabaseRowsValues(app, first, rowIDs)
		if err != nil {
			return nil, err
		}
		reader, err := newDatabasePropertyAccessReaderOfRows(app, source.principalID, []string{source.dataSourceID}, rowIDs)
		if err != nil {
			return nil, err
		}
		for _, index := range indexes {
			target := targets[index]
			rows := make([]storedNotionDatabaseRowPageProperty, len(definitions))
			copy(rows, definitions)
			for at := range rows {
				if value, found := values[[2]string{target.Authority.RowID, rows[at].ID}]; found {
					rows[at].ValueType = sql.NullString{String: value.Type, Valid: true}
					rows[at].Value = sql.NullString{String: value.Value, Valid: true}
					rows[at].Spans = sql.NullString{String: value.Spans, Valid: true}
				}
			}
			projected, found, err := projectNotionRowPagePropertyOf(app, target, rows, propertyID, fileIssuer, contexts,
				func() (*notionRowPropertyAccess, error) {
					return notionRowPropertyAccessWith(reader, target.Authority, rows), nil
				})
			if err != nil {
				return nil, err
			}
			if found {
				shown[index] = &projected
			}
		}
	}
	return shown, nil
}

// loadStoredNotionDatabasePropertyDefinitions is a row's data source's
// properties as loadStoredNotionDatabaseRowPageProperties reads them for
// it, with no row's values: those are the same for every row of the source.
func loadStoredNotionDatabasePropertyDefinitions(
	app core.App,
	authority databaseRowPageAuthority,
) ([]storedNotionDatabaseRowPageProperty, error) {
	params := dbx.Params{
		"ownerId": authority.OwnerID, "workspaceId": authority.WorkspaceID,
		"pageId": authority.ContainerPageID, "dataSourceId": authority.DataSourceID,
		"limit": maxDatabaseQueryProperties + 1,
	}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return nil, err
	}
	rows := []storedNotionDatabaseRowPageProperty{}
	err = app.DB().NewQuery(`
		SELECT [[property]].[[id]], [[property]].[[type]], [[property]].[[name]], [[property]].[[config]]
		FROM {{leafen_database_properties}} AS [[property]]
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
	return storedNotionDatabaseRowPagePropertiesRead(app, authority, rows)
}

// loadStoredNotionDatabaseRowsValues is the stored values of rows of one
// database, by row and property, as loadStoredNotionDatabaseRowPageProperties
// joins them to the properties of each.
func loadStoredNotionDatabaseRowsValues(
	app core.App,
	authority databaseRowPageAuthority,
	rowIDs []string,
) (map[[2]string]storedGraphRowValue, error) {
	params := dbx.Params{
		"ownerId": authority.OwnerID, "pageId": authority.ContainerPageID, "workspaceId": authority.WorkspaceID,
	}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return nil, err
	}
	values := make(map[[2]string]storedGraphRowValue, len(rowIDs))
	for start := 0; start < len(rowIDs); start += 500 {
		encoded, err := json.Marshal(rowIDs[start:min(start+500, len(rowIDs))])
		if err != nil {
			return nil, err
		}
		params["rowIds"] = string(encoded)
		stored := []storedGraphRowValue{}
		if err := app.DB().NewQuery(`
			SELECT [[row_id]], [[property_id]], [[type]], [[value]], [[spans]]
			FROM {{leafen_database_row_values}}
			WHERE [[owner]]={:ownerId} AND [[page_id]] IN (` + pages + `) AND [[workspace_id]]={:workspaceId}
				AND [[row_id]] IN (SELECT [[value]] FROM json_each({:rowIds}))
		`).Bind(params).All(&stored); err != nil {
			return nil, err
		}
		if stored, err = withGraphCellsAhead(app, authority.ContainerPageID, rowIDs[start:min(start+500, len(rowIDs))], stored); err != nil {
			return nil, err
		}
		for _, value := range stored {
			values[[2]string{value.RowID, value.PropertyID}] = value
		}
	}
	return values, nil
}
