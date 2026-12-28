package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A table's row stands in a table alone: elsewhere its cells show as lines of
// their own, the table gone. Until 2026-12-28 only a change touching a table
// was checked, and one that put rows at the page's top with no table in it
// went in: blocks chosen by Escape over a table, cut and pasted, left its rows
// there bare. Now the public API's and an agent's change that would put one
// elsewhere is refused, and a window's, which an earlier version may have
// left open, puts its rows in tables (content_graph_loose_table_rows_sent.go).
//
// The rows left bare go in tables as the server starts
// (content_graph_loose_table_rows_mend.go). One that couldn't may still be
// edited and deleted, and moved among the blocks beside it.

// graphTableRowsPlaced are the rows a change makes or moves, by where in the
// change it does, as virtual has the blocks after it.
func graphTableRowsPlaced(operations []graphOperation, virtual map[string]graphTableValidationBlock) map[string]int {
	placed := map[string]int{}
	for index, operation := range operations {
		id := ""
		switch operation.Kind {
		case graphOperationKindUpsertBlock:
			id = operation.Block.ID
		case graphOperationKindMoveBlock:
			id = operation.Move.BlockID
		default:
			continue
		}
		if virtual[id].Type == graphBlockTypeTableRow {
			placed[id] = index
		}
	}
	return placed
}

// looseTableRows are the rows among blocks that stand outside a table, by the
// block that holds each, "" for the page's top.
func looseTableRows(blocks map[string]graphTableValidationBlock) map[string]string {
	loose := map[string]string{}
	for id, block := range blocks {
		if block.Type == graphBlockTypeTableRow && blocks[block.ParentID].Type != graphBlockTypeTable {
			loose[id] = block.ParentID
		}
	}
	return loose
}

// refuseLooseTableRow refuses a row a change puts outside a table, saying
// where in the change it is.
func refuseLooseTableRow(placed map[string]int, row graphTableValidationBlock) error {
	const message = "A table row must be a direct child of a table."
	index, named := placed[row.ID]
	if !named {
		return graphInputError(errorCodeGraphInvalid, message)
	}
	where := "at the page's top"
	if row.ParentID != "" {
		where = fmt.Sprintf("under %q, which is no table", row.ParentID)
	}
	return graphRefused(errorCodeGraphInvalid, message,
		"operations[%d] puts table row %q %s: put it in a table, or make one around it in the same change", index, row.ID, where)
}

// tableRowStoodLoose tells whether the page's history has the row where the
// change puts it without a table there: at the page's top, or inside a block that
// was never a table. One turned from a table held it as a table does.
func tableRowStoodLoose(app core.App, pageID string, row graphTableValidationBlock) (bool, error) {
	stood, err := graphBlockStoodUnder(app, pageID, row.ID, row.ParentID)
	if err != nil || !stood || row.ParentID == "" {
		return stood, err
	}
	var tables int
	err = app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_page_history_block_spans}}
			WHERE [[page_id]]={:pageId} AND [[block_id]]={:parentId} AND [[type]]={:table})
			OR EXISTS(SELECT 1 FROM {{leafen_blocks}} WHERE [[page_id]]={:pageId} AND [[id]]={:parentId} AND [[type]]={:table})
	`).Bind(dbx.Params{"pageId": pageID, "parentId": row.ParentID, "table": graphBlockTypeTable}).Row(&tables)
	return tables == 0, err
}

// refuseTableRowsAlone refuses a block move or copy that takes rows out of
// their table: the rows among the blocks it takes (roots), or the blocks
// inside one of them that is a table (`inside`).
func refuseTableRowsAlone(app core.App, ownerID, pageID, blockID string, roots []storedBlockMoveRoot, inside bool) error {
	ids, column := []string{blockID}, "[[parent_id]]"
	if !inside {
		column = "[[id]]"
		for _, root := range roots[1:] {
			ids = append(ids, root.ID)
		}
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows := []struct {
		ID      string `db:"id"`
		TableID string `db:"table_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[table]].[[id]] AS [[table_id]] FROM {{leafen_blocks}} AS [[row]]
		JOIN {{leafen_blocks}} AS [[table]] ON [[table]].[[id]]=[[row]].[[parent_id]] AND [[table]].[[page_id]]=[[row]].[[page_id]]
		WHERE [[row]].[[owner]]={:owner} AND [[row]].[[page_id]]={:pageId} AND [[row]].` + column + ` IN (SELECT [[value]] FROM json_each({:ids}))
			AND [[row]].[[type]]={:row} AND [[table]].[[type]]={:table}
		LIMIT 1
	`).Bind(dbx.Params{
		"owner": ownerID, "pageId": pageID, "ids": string(encoded), "row": graphBlockTypeTableRow, "table": graphBlockTypeTable,
	}).All(&rows); err != nil || len(rows) == 0 {
		return err
	}
	return blockMoveRefused("block %q is a row of table %q, which goes with its table: name the table", rows[0].ID, rows[0].TableID)
}
