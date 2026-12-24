package app

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version's table shows its rows as the view it is drawn by orders them,
// as the database shows them (databaseNaturalOrder): the rows the view had
// placed by then first, then the rest, the newest first; or, by a view that
// keeps no order of its own, by their places. A version read by its rows'
// places alone showed a table upside down beside the database under it.

// pageHistoryPreviewRow is a row a version's table shows.
type pageHistoryPreviewRow struct {
	ID         string `db:"id"`
	HasContent bool   `db:"has_content"`
	Returned   bool   `db:"returned"`
}

// pageHistoryPreviewRows reads the first rows a source had then
// (page_history_rows_then.go), in the order given.
//
// Each row's page names it with its icon as a table does: its own, or
// a page's, with lines when it holds anything (now: the history keeps a
// row's icon, not when its body filled). They are read in their order from
// a row index up to the limit; the creation time that keeps later rows out
// is read after (+), or SQLite, which keeps no statistics, takes the index
// by creation time and sorts every row of the source.
// Whether each had come back from trash by then, which a version that
// brings it back marks as the row alone (the web's pageHistoryChanges.ts).
func pageHistoryPreviewRows(
	app core.App, sourceID string, order databaseNaturalOrder, then *pageHistoryThen, limit int,
) ([]pageHistoryPreviewRow, error) {
	held, err := then.rowsOf(app, sourceID)
	if err != nil {
		return nil, err
	}
	read := func(placed []string, from, more, by string, limit int) ([]pageHistoryPreviewRow, error) {
		encoded, err := json.Marshal(append([]string{}, placed...))
		if err != nil {
			return nil, err
		}
		rows := []pageHistoryPreviewRow{}
		err = app.DB().NewQuery(`
			SELECT [[row]].[[id]], COALESCE(` + pageHasContentSQL + `, 0) AS [[has_content]],
				` + databaseRowBackByAtSQL("[[row]].[[id]]") + ` AS [[returned]]
			FROM ` + from + `{{leafen_database_rows}} AS [[row]]
			LEFT JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[id]]
			LEFT JOIN {{leafen_database_row_trash}} AS [[trash]] ON [[trash]].[[row_id]] = [[row]].[[id]]
			WHERE ` + databaseSourceRowsSQL("[[row]]", "{:sourceId}") + ` AND ` + pageHistoryRowMadeThenSQL("[[row]]") + `
				AND NOT ` + pageHistoryRowInTrashThenSQL("[[trash]]") + `
				AND NOT ` + databaseRowAwayAtSQL("[[row]].[[id]]") + more + `
			ORDER BY ` + by + ` LIMIT {:limit}
		`).Bind(held.params(dbx.Params{"sourceId": sourceID, "placed": string(encoded), "limit": limit})).All(&rows)
		return rows, err
	}
	if order.Mode == databaseNaturalOrderPosition {
		return read(nil, "", "", `[[row]].[[position]], [[row]].[[id]]`, limit)
	}
	rows := []pageHistoryPreviewRow{}
	// Those placed a part at a time, as a view may have placed many more than are shown.
	for part := range slices.Chunk(order.Order, max(limit*2, 1)) {
		found, err := read(part, `json_each({:placed}) AS [[placed]] CROSS JOIN `,
			` AND [[row]].[[id]] = [[placed]].[[value]]`, `[[placed]].[[key]]`, limit-len(rows))
		if err != nil {
			return nil, err
		}
		if rows = append(rows, found...); len(rows) == limit {
			return rows, nil
		}
	}
	rest, err := read(order.Order, "", ` AND [[row]].[[id]] NOT IN (SELECT [[value]] FROM json_each({:placed}))`,
		`[[row]].[[created]] DESC, [[row]].[[id]]`, limit-len(rows))
	return append(rows, rest...), err
}

// firstRowOrder is the order the first of a version's tabs of a source gives
// its rows, whose first rows its table holds.
func (database *pageHistoryDatabaseWire) firstRowOrder(kept pageHistoryDatabaseState) databaseNaturalOrder {
	first := -1
	for index, view := range kept.Views {
		if view.ContainerID != database.BlockID && (view.ContainerID != "" || database.Linked) ||
			dashboardWidgetOwner(view.Config) != "" {
			continue
		}
		if first < 0 || view.Position < kept.Views[first].Position ||
			view.Position == kept.Views[first].Position && view.ID < kept.Views[first].ID {
			first = index
		}
	}
	if first < 0 {
		return databaseNaturalOrder{}
	}
	return parseDatabaseNaturalOrder(string(kept.Views[first].Config))
}

// fillPageHistoryRowOrders names the rows each of a version's tables shows
// in the order of each of its views, by the orders those keep, where that
// isn't the order they come in.
func fillPageHistoryRowOrders(app core.App, database *pageHistoryDatabaseWire, orders map[string]databaseNaturalOrder) error {
	if err := fillPageHistoryTableRowOrders(app, database, database.Views, orders); err != nil {
		return err
	}
	for index := range database.Sources {
		if err := fillPageHistoryTableRowOrders(app, &database.Sources[index], database.Views, orders); err != nil {
			return err
		}
	}
	return nil
}

// pageHistoryRowPlace is what orders a row in a view.
type pageHistoryRowPlace struct {
	ID       string `db:"id"`
	Position string `db:"position"`
	Created  int64  `db:"created"`
}

func fillPageHistoryTableRowOrders(
	app core.App, table *pageHistoryDatabaseWire, views []pageHistoryDatabaseViewWire, orders map[string]databaseNaturalOrder,
) error {
	if len(table.Rows) < 2 {
		return nil
	}
	shown := make([]string, 0, len(table.Rows))
	for _, row := range table.Rows {
		shown = append(shown, row.ID)
	}
	encoded, err := json.Marshal(shown)
	if err != nil {
		return err
	}
	rows := []pageHistoryRowPlace{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[position]], [[row]].[[created]] FROM {{leafen_database_rows}} AS [[row]]
		WHERE [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:rows}))
		ORDER BY [[row]].[[position]], [[row]].[[id]]
	`).Bind(dbx.Params{"rows": string(encoded)}).All(&rows); err != nil {
		return err
	}
	for _, view := range views {
		order, known := orders[view.ID]
		if !known || view.DataSourceID != table.DataSourceID {
			continue
		}
		ordered := slices.Clone(rows)
		if order.Mode != databaseNaturalOrderPosition {
			slices.SortFunc(ordered, func(left, right pageHistoryRowPlace) int {
				leftAt, leftPlaced := order.Placed[left.ID]
				rightAt, rightPlaced := order.Placed[right.ID]
				switch {
				case leftPlaced && rightPlaced:
					return leftAt - rightAt
				case leftPlaced:
					return -1
				case rightPlaced:
					return 1
				}
				return cmp.Or(cmp.Compare(right.Created, left.Created), strings.Compare(left.ID, right.ID))
			})
		}
		ids := make([]string, 0, len(ordered))
		for _, row := range ordered {
			ids = append(ids, row.ID)
		}
		if slices.Equal(ids, shown) {
			continue
		}
		if table.RowOrders == nil {
			table.RowOrders = map[string][]string{}
		}
		table.RowOrders[view.ID] = ids
	}
	return nil
}

// hideRowsFromOrders has a table's orders name none of the rows kept from
// its reader.
func (database *pageHistoryDatabaseWire) hideRowsFromOrders() {
	shown := make(map[string]bool, len(database.Rows))
	for _, row := range database.Rows {
		shown[row.ID] = true
	}
	for viewID, ids := range database.RowOrders {
		database.RowOrders[viewID] = slices.DeleteFunc(ids, func(id string) bool { return !shown[id] })
	}
}
