package app

import (
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const nativeTableRowsBackInTablesChecksum = "412e86a5e82a79bcb3928d378005a08b46a2aabc14affdb974018517713f40e6"

// 1056: rows an earlier version left outside a table go back in one
// (content_graph_loose_table_rows_mend.go), on every page that holds any.

// putTableRowsBackInTables is the migration's content: every page's rows
// standing outside a table go in tables, some pages at a time.
func putTableRowsBackInTables(app core.App) error {
	found := []string{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[row]].[[page_id]] FROM {{leafen_blocks}} AS [[row]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[page_id]]
		WHERE [[row]].[[type]] = {:row} AND NOT EXISTS (
			SELECT 1 FROM {{leafen_blocks}} AS [[holder]]
			WHERE [[holder]].[[id]] = [[row]].[[parent_id]] AND [[holder]].[[page_id]] = [[row]].[[page_id]] AND [[holder]].[[type]] = {:table}
		)
		ORDER BY [[row]].[[page_id]]
	`).Bind(dbx.Params{"row": graphBlockTypeTableRow, "table": graphBlockTypeTable}).Column(&found); err != nil {
		return err
	}
	pages, tables := 0, 0
	for window := range slices.Chunk(found, 500) {
		rows, err := loadLooseTableRows(app, window)
		if err != nil {
			return err
		}
		settled, made, err := putLooseTableRowsInTables(app, rows)
		if err != nil {
			return err
		}
		pages, tables = pages+settled, tables+made
	}
	if tables > 0 {
		app.Logger().Info("table rows left outside a table put back in one", "pages", pages, "tables", tables)
	}
	return nil
}

// validateTableRowsBackInTables is its check: the tables it reads and writes are there.
func validateTableRowsBackInTables(app core.App) error {
	for _, table := range []string{"leafen_blocks", "leafen_ygo_structural_documents"} {
		if !app.HasTable(table) {
			return errors.New("table rows outside a table: the table " + table + " is missing")
		}
	}
	return nil
}
