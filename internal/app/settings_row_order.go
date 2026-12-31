package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The order a view keeps of its rows (databaseViewRowOrderKey) as someone
// reads it whom some of those rows don't open to: without them, so that
// neither their IDs nor how many there are show. They are the rows the view's
// query leaves out for them (databaseQueryHiddenRows), and all but those they
// open where they read the database by these alone (databaseShowsRowsAlone).
// What they write back keeps each where it stands among the others: an update
// is put into the order as it is kept row by row (rebaseViewRowOrder), and a
// view written whole is read here as an update of what they were shown. One
// written with no order keeps the view's (newViewsKeepOwnOrder), and one that
// names the others, as an agent's change of the stored view does, says the
// whole order itself.

// rowsHidden are the rows of a data source that don't open to a reader: those
// it lists, or, where open is given, every one but those.
type rowsHidden struct {
	listed map[string]bool
	open   map[string]pageAccessRole
}

func (rows rowsHidden) none() bool { return rows.open == nil && len(rows.listed) == 0 }

func (rows rowsHidden) hides(id string) bool {
	if rows.open != nil {
		return rows.open[id] == pageAccessRoleNone
	}
	return rows.listed[id]
}

// hiddenRows are the rows of a data source that don't open to the reader. A
// visitor is shown none in the trash either.
func (sight *settingsSight) hiddenRows(dataSourceID string) (rowsHidden, error) {
	if hidden, read := sight.rows[dataSourceID]; read {
		return hidden, nil
	}
	hidden, err := sight.readHiddenRows(dataSourceID)
	if err == nil {
		sight.rows[dataSourceID] = hidden
	}
	return hidden, err
}

func (sight *settingsSight) readHiddenRows(dataSourceID string) (rowsHidden, error) {
	app, readerID := sight.values.app, sight.values.readerID
	if alone, err := databaseShowsRowsAlone(app, readerID, dataSourceID); err != nil {
		return rowsHidden{}, err
	} else if alone {
		open, err := loadRowsOpenAlone(app, readerID, dataSourceID)
		return rowsHidden{open: open}, err
	}
	ids, err := databaseQueryHiddenRows(app, readerID, dataSourceID)
	if err != nil {
		return rowsHidden{}, err
	}
	if readerID == "" {
		trashed := []string{}
		if err := app.DB().NewQuery(`
			SELECT [[trash]].[[row_id]] FROM {{leafen_data_sources}} AS [[source]]
			CROSS JOIN {{leafen_database_row_trash}} AS [[trash]] ON [[trash]].[[workspace_id]] = [[source]].[[workspace_id]]
			CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[trash]].[[row_id]] AND [[row]].[[data_source_id]] = [[source]].[[id]]
			WHERE [[source]].[[id]] = {:dataSourceId}
		`).Bind(dbx.Params{"dataSourceId": dataSourceID}).Column(&trashed); err != nil {
			return rowsHidden{}, err
		}
		ids = append(ids, trashed...)
	}
	listed := make(map[string]bool, len(ids))
	for _, id := range ids {
		listed[id] = true
	}
	return rowsHidden{listed: listed}, nil
}

// rowOrderShown is a view's settings with the order of its rows as the reader
// is shown it, and whether that differs from the one kept.
func (sight *settingsSight) rowOrderShown(dataSourceID string, config map[string]any) (map[string]any, bool, error) {
	order, _ := config[databaseViewRowOrderKey].([]any)
	if len(order) == 0 || dataSourceID == "" {
		return config, false, nil
	}
	hidden, err := sight.hiddenRows(dataSourceID)
	if err != nil || hidden.none() {
		return config, false, err
	}
	shown := make([]any, 0, len(order))
	for _, row := range order {
		if id, _ := row.(string); !hidden.hides(id) {
			shown = append(shown, row)
		}
	}
	if len(shown) == len(order) {
		return config, false, nil
	}
	config = maps.Clone(config)
	config[databaseViewRowOrderKey] = shown
	return config, true, nil
}

// keepRowOrder is a view's settings as written with the rows that don't open
// to the writer where they stand in the order kept; base is what the writer
// says they read, nil for a view written whole.
func (sight *settingsSight) keepRowOrder(viewID, dataSourceID string, base, written json.RawMessage) (keptBase, kept json.RawMessage, err error) {
	next := parseDatabaseNaturalOrder(string(written))
	if next.Mode == databaseNaturalOrderPosition {
		return base, written, nil
	}
	if base != nil {
		if read := parseDatabaseNaturalOrder(string(base)); read.Mode != databaseNaturalOrderNewest || len(next.Order) == 0 {
			return base, written, nil // Put into the order kept, row by row (rebaseViewRowOrder).
		}
	}
	stored, sourceID, err := sight.storedRowOrder(viewID, dataSourceID)
	if err != nil || !slices.ContainsFunc(stored.Order, func(id string) bool { return !next.has(id) }) {
		return base, written, err
	}
	hidden, err := sight.hiddenRows(sourceID)
	if err != nil {
		return base, written, err
	}
	shown := slices.DeleteFunc(slices.Clone(stored.Order), func(id string) bool { return hidden.hides(id) && !next.has(id) })
	if len(shown) == len(stored.Order) {
		return base, written, nil
	}
	if len(shown) == 0 {
		// They were shown a view that has placed no row: those it has placed
		// stay first, and the writer's follow them.
		if kept, err = withDatabaseViewRowOrder(written, append(slices.Clone(stored.Order), next.Order...)); err == nil && base != nil {
			base, err = withDatabaseViewRowOrder(base, stored.Order)
		}
		return base, kept, err
	}
	if base != nil {
		return base, written, nil
	}
	read := databaseNaturalOrderOf(shown)
	placed, err := loadViewOrderShown(sight.values.app, read, next)
	if err != nil {
		return base, written, err
	}
	kept, err = withDatabaseViewRowOrder(written, mergeViewRowOrder(read, placed, next, stored))
	return base, kept, err
}

// storedRowOrder is the order a view keeps of its rows, and the data source
// it is of: for a view that is gone and being brought back, the one it had.
func (sight *settingsSight) storedRowOrder(viewID, dataSourceID string) (databaseNaturalOrder, string, error) {
	stored := struct {
		DataSourceID string `db:"data_source_id"`
		Config       string `db:"config"`
	}{}
	app := sight.values.app
	if found, err := queryOne(app.DB().NewQuery(`SELECT [[data_source_id]], [[config]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": viewID}), &stored); err != nil {
		return databaseNaturalOrder{}, "", err
	} else if found {
		return parseDatabaseNaturalOrder(stored.Config), stored.DataSourceID, nil
	}
	if dataSourceID == "" {
		return databaseNaturalOrder{}, "", nil
	}
	if hidden, err := sight.hiddenRows(dataSourceID); err != nil || hidden.none() {
		return databaseNaturalOrder{}, "", err
	}
	settings, err := settingsBroughtBack(app, sight.pageID, dataSourceID, viewID)
	if err != nil || settings == nil {
		return databaseNaturalOrder{}, "", err
	}
	config, err := json.Marshal(settings)
	return parseDatabaseNaturalOrder(string(config)), dataSourceID, err
}
