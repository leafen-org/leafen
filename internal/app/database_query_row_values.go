package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// loadDatabaseQueryValues reads rows' values on the pages a query reads, a
// cell its property's change of type hasn't reached as the new type makes it
// (putDatabaseCellsAhead).
func loadDatabaseQueryValues(
	app core.App,
	owner string,
	pages []string,
	rowIDs []string,
) (map[string]map[string]graphRowValue, error) {
	result := make(map[string]map[string]graphRowValue, len(rowIDs))
	if len(rowIDs) == 0 {
		return result, nil
	}
	params := dbx.Params{"owner": owner, "pages": databaseQueryPagesJSON(pages)}
	placeholders := make([]string, len(rowIDs))
	for index, rowID := range rowIDs {
		key := fmt.Sprintf("row%d", index)
		params[key] = rowID
		placeholders[index] = "{:" + key + "}"
		result[rowID] = map[string]graphRowValue{}
	}
	page, err := databaseRowReadPageSQL(app, databaseValueSourceSQL, "[[page_id]]")
	if err != nil {
		return nil, err
	}
	stored := []storedDatabaseQueryValue{}
	err = app.DB().NewQuery(`
		SELECT [[row_id]], [[property_id]], [[type]], [[value]], [[spans]]
		FROM {{leafen_database_row_values}}
		WHERE [[owner]] = {:owner} AND ` + page + ` IN (SELECT [[value]] FROM json_each({:pages}))
			AND [[row_id]] IN (` + strings.Join(placeholders, ",") + `)
		ORDER BY [[row_id]], [[property_id]]
	`).Bind(params).All(&stored)
	if err != nil {
		return nil, err
	}
	for _, value := range stored {
		result[value.RowID][value.PropertyID] = graphRowValue{
			Type: value.Type, Value: json.RawMessage(value.Value), Spans: databaseStoredSpans(value.Spans),
		}
	}
	return result, putDatabaseCellsAhead(app, pages, rowIDs, result)
}

// loadDatabaseQueryRowValues reads some rows' values of the source's page.
func loadDatabaseQueryRowValues(app core.App, owner, pageID string, rowIDs []string) (map[string]map[string]graphRowValue, error) {
	result := make(map[string]map[string]graphRowValue, len(rowIDs))
	if len(rowIDs) == 0 {
		return result, nil
	}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"owner": owner, "pageId": pageID, "rows": string(encoded)}
	pages, err := databasePartPagesSQL(app, params, "pageId")
	if err != nil {
		return nil, err
	}
	stored := []storedDatabaseQueryValue{}
	if err := app.DB().NewQuery(`
		SELECT [[row_id]], [[property_id]], [[type]], [[value]], [[spans]]
		FROM {{leafen_database_row_values}}
		WHERE [[owner]] = {:owner} AND [[page_id]] IN (` + pages + `)
			AND [[row_id]] IN (SELECT [[value]] FROM json_each({:rows}))
	`).Bind(params).All(&stored); err != nil {
		return nil, err
	}
	for _, value := range stored {
		values, ok := result[value.RowID]
		if !ok {
			values = map[string]graphRowValue{}
			result[value.RowID] = values
		}
		values[value.PropertyID] = graphRowValue{
			Type: value.Type, Value: json.RawMessage(value.Value), Spans: databaseStoredSpans(value.Spans),
		}
	}
	return result, putDatabaseCellsAhead(app, []string{pageID}, rowIDs, result)
}
