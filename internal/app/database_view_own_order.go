package app

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every view made keeps its own order of its rows from the start
// (databaseViewRowOrderKey, the web's viewRowOrder.ts), so a card dragged on
// a board moves no row of the table beside it. Most roads say that order: a
// new view's rows show newest first, a file's in the file's order. A view
// made by a change that says none — a template's, a wiki's, a form's
// responses, the table beside a new chart, a copy of a view from before
// views kept one — takes the order its rows show in as it is made, here,
// where every change to a database is settled.

// newViewsKeepOwnOrder gives each view the operations make, or write without
// the order it keeps, that order, and says how many it gave one: the
// writer's screen reads those again. A view that shares its database's one
// order from before stays as it is, and so does one of more rows than a view
// places.
func newViewsKeepOwnOrder(app core.App, operations []graphOperation) ([]graphOperation, int, error) {
	without := func(operation graphOperation) bool {
		return operation.Kind == graphOperationKindUpsertView && operation.View != nil &&
			parseDatabaseNaturalOrder(string(operation.View.Config)).Mode == databaseNaturalOrderPosition
	}
	ids := []string{}
	for _, operation := range operations {
		if without(operation) {
			ids = append(ids, operation.View.ID)
		}
	}
	if len(ids) == 0 {
		return operations, 0, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, 0, err
	}
	stored := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Config       string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]], [[config]] FROM {{leafen_database_views}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&stored); err != nil {
		return nil, 0, err
	}
	kept := map[[2]string]databaseNaturalOrder{}
	for _, view := range stored {
		kept[[2]string{view.ID, view.DataSourceID}] = parseDatabaseNaturalOrder(view.Config)
	}
	given, placed, own := 0, map[string]databaseNaturalOrder{}, slices.Clone(operations)
	for index, operation := range own {
		if !without(operation) {
			continue
		}
		view := *operation.View
		order, known := kept[[2]string{view.ID, view.DataSourceID}]
		if !known {
			if order, known = placed[view.DataSourceID]; !known {
				if order, err = databaseRowsAsPlaced(app, view.DataSourceID, operations); err != nil {
					return nil, 0, err
				}
				placed[view.DataSourceID] = order
			}
		}
		if view.Config, err = withPlacedRowOrder(view.Config, order); err != nil {
			return nil, 0, err
		}
		if bytes.Equal(view.Config, operation.View.Config) {
			continue
		}
		own[index].View = &view
		given++
	}
	return own, given, nil
}

// databaseRowsAsPlaced is a data source's rows by their places in the
// database, as a view without an order of its own shows them, once the
// operations are applied: newest first while it has none, and the database's
// own order still for more than a view places.
func databaseRowsAsPlaced(app core.App, dataSourceID string, operations []graphOperation) (databaseNaturalOrder, error) {
	rows := []placedDatabaseRow{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[position]] FROM {{leafen_database_rows}} AS [[row]]
		WHERE ` + databaseSourceRowsSQL("[[row]]", "{:dataSourceId}") + ` LIMIT {:limit}
	`).Bind(dbx.Params{"dataSourceId": dataSourceID, "limit": importViewPlacedRowsMax + 1}).All(&rows); err != nil {
		return databaseNaturalOrder{}, err
	}
	changed := map[string]bool{}
	made := []placedDatabaseRow{}
	for _, operation := range slices.Backward(operations) {
		switch {
		case operation.Kind == graphOperationKindUpsertRow && operation.Row != nil && !changed[operation.Row.ID]:
			changed[operation.Row.ID] = true
			if operation.Row.DataSourceID == dataSourceID {
				made = append(made, placedDatabaseRow{ID: operation.Row.ID, Position: operation.Row.Position})
			}
		case operation.Kind == graphOperationKindDeleteRow && operation.RowDeletion != nil:
			changed[operation.RowDeletion.ID] = true
		}
	}
	rows = slices.DeleteFunc(rows, func(row placedDatabaseRow) bool { return changed[row.ID] })
	return databasePlacedOrder(append(rows, made...)), nil
}

type placedDatabaseRow struct {
	ID       string `db:"id"`
	Position string `db:"position"`
}

func databasePlacedOrder(rows []placedDatabaseRow) databaseNaturalOrder {
	switch {
	case len(rows) > importViewPlacedRowsMax:
		return databaseNaturalOrder{}
	case len(rows) == 0:
		return databaseNaturalOrder{Mode: databaseNaturalOrderNewest}
	}
	slices.SortFunc(rows, func(left, right placedDatabaseRow) int {
		return cmp.Or(strings.Compare(left.Position, right.Position), strings.Compare(left.ID, right.ID))
	})
	ids := make([]string, len(rows))
	for index, row := range rows {
		ids[index] = row.ID
	}
	return databaseNaturalOrderOf(ids)
}

// withPlacedRowOrder is a view's settings with the order given as its own, or
// as they are for an order a view can't hold.
func withPlacedRowOrder(config json.RawMessage, order databaseNaturalOrder) (json.RawMessage, error) {
	if order.Mode == databaseNaturalOrderPosition {
		return config, nil
	}
	ordered, err := withDatabaseViewRowOrder(config, order.Order)
	if err != nil || len(ordered) > maxGraphChangeBytes {
		return config, err
	}
	return ordered, nil
}

// viewOrdersAsPlaced are the orders of data sources' rows by their places,
// each read once: what a copy of a view that keeps no order of its own
// starts with.
type viewOrdersAsPlaced map[string]databaseNaturalOrder

// config is a view's settings with an order of its own: the one it keeps, or
// its data source's rows as they are placed now.
func (orders viewOrdersAsPlaced) config(app core.App, dataSourceID string, config json.RawMessage) (json.RawMessage, error) {
	if parseDatabaseNaturalOrder(string(config)).Mode != databaseNaturalOrderPosition {
		return config, nil
	}
	order, read := orders[dataSourceID]
	if !read {
		var err error
		if order, err = databaseRowsAsPlaced(app, dataSourceID, nil); err != nil {
			return nil, err
		}
		orders[dataSourceID] = order
	}
	return withPlacedRowOrder(config, order)
}
