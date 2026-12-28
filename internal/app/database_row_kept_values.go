package app

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database page that becomes a page keeps its values (a row moved into a
// page comes back by "실행 취소" with its values). They wait by the page and
// its property, and when the page goes
// back into that data source it takes again those its properties still hold;
// another database starts it without them. Its files values hold
// their files meanwhile (database_row_kept_files.go).

// keepDatabaseRowPageValues keeps the row's values but its title, in place of
// those it kept from that database before: what it left in another waits there
// still.
func keepDatabaseRowPageValues(app core.App, authority databaseRowPageAuthority) error {
	replaced, err := forgetDatabaseRowKeptValues(app, `[[page_id]] = {:pageId} AND [[data_source_id]] = {:sourceId}`,
		dbx.Params{"pageId": authority.RowID, "sourceId": authority.DataSourceID})
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_database_row_kept_values}}
			([[page_id]], [[data_source_id]], [[property_id]], [[type]], [[value]], [[spans]], [[kept]])
		SELECT [[row_id]], {:sourceId}, [[property_id]], [[type]], [[value]], COALESCE([[spans]], ''), {:now}
		FROM {{leafen_database_row_values}}
		WHERE [[row_id]] = {:rowId} AND [[page_id]] = {:pageId} AND [[type]] != 'title'
		ON CONFLICT ([[page_id]], [[property_id]]) DO UPDATE SET [[data_source_id]] = excluded.[[data_source_id]],
			[[type]] = excluded.[[type]], [[value]] = excluded.[[value]], [[spans]] = excluded.[[spans]], [[kept]] = excluded.[[kept]]
	`).Bind(dbx.Params{
		"rowId": authority.RowID, "pageId": authority.ContainerPageID, "sourceId": authority.DataSourceID,
		"now": time.Now().UTC().UnixMilli(),
	}).Execute(); err != nil {
		return err
	}
	return releaseDatabaseRowKeptFiles(app, replaced)
}

// withoutValuesComingBack are the operations without the values their rows
// bring back to the database they left them in, which are as they were there.
func withoutValuesComingBack(app core.App, operations []graphOperation) ([]graphOperation, error) {
	judged := slices.Clone(operations)
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil {
			continue
		}
		left := []struct {
			PropertyID string `db:"property_id"`
			Value      string `db:"value"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[property_id]], [[value]] FROM {{leafen_database_row_kept_values}}
			WHERE [[page_id]] = {:pageId} AND [[data_source_id]] = {:sourceId}
		`).Bind(dbx.Params{"pageId": operation.Row.ID, "sourceId": operation.Row.DataSourceID}).All(&left); err != nil {
			return nil, err
		}
		if len(left) == 0 {
			continue
		}
		row := *operation.Row
		row.Values = maps.Clone(row.Values)
		for _, cell := range left {
			if value, written := row.Values[cell.PropertyID]; written && jsonEquivalent([]byte(cell.Value), value.Value) {
				delete(row.Values, cell.PropertyID)
			}
		}
		judged[index].Row = &row
	}
	return judged, nil
}

// databaseRowPageKeeps is whether the page left a value in a property.
func databaseRowPageKeeps(app core.App, pageID, propertyID string) (bool, error) {
	var keeps bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_row_kept_values}} WHERE [[page_id]] = {:pageId} AND [[property_id]] = {:propertyId})`).
		Bind(dbx.Params{"pageId": pageID, "propertyId": propertyID}).Row(&keeps)
	return keeps, err
}

// databaseRowPageKeptValues are the page's kept values from this data source
// whose properties it still has, with the same type, but those its database
// works out or numbers itself: the page comes back with a new ID (a row
// with ID 1 moved out and back comes back as 10 with its other values). A
// files value comes back with the files still whole.
func databaseRowPageKeptValues(app core.App, pageID, dataSourceID, containerPageID string) (map[string]graphRowValue, error) {
	held := []struct {
		PropertyID  string `db:"property_id"`
		WorkspaceID string `db:"workspace_id"`
		Type        string `db:"type"`
		Value       string `db:"value"`
		Spans       string `db:"spans"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[held]].[[property_id]], [[property]].[[workspace_id]], [[held]].[[type]], [[held]].[[value]], [[held]].[[spans]]
		FROM {{leafen_database_row_kept_values}} AS [[held]]
		JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]] = [[held]].[[property_id]]
		WHERE [[held]].[[page_id]] = {:pageId} AND [[held]].[[data_source_id]] = {:sourceId}
			AND [[property]].[[data_source_id]] = {:sourceId} AND [[property]].[[page_id]] = {:containerId}
			AND [[property]].[[type]] = [[held]].[[type]] AND ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + `
	`).Bind(dbx.Params{"pageId": pageID, "sourceId": dataSourceID, "containerId": containerPageID}).All(&held); err != nil {
		return nil, err
	}
	values := map[string]graphRowValue{}
	for _, cell := range held {
		raw := json.RawMessage(cell.Value)
		if _, uncarried := databaseRowPageMoveUncarriedTypes[cell.Type]; uncarried || !json.Valid(raw) {
			continue
		}
		if cell.Type == graphValueTypeFiles {
			whole, some, err := databaseRowKeptFilesWhole(app, cell.WorkspaceID, raw)
			if err != nil {
				return nil, err
			} else if !some {
				continue
			}
			raw = whole
		}
		values[cell.PropertyID] = graphRowValue{Type: cell.Type, Value: raw, Spans: databaseStoredSpans(cell.Spans)}
	}
	return values, nil
}

// forgetDatabaseRowPageValues forgets every value the page keeps, and lets go
// of the files they held.
func forgetDatabaseRowPageValues(app core.App, pageID string) error {
	return dropDatabaseRowKeptValues(app, `[[page_id]] = {:pageId}`, dbx.Params{"pageId": pageID})
}
