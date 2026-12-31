package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A table's block says its merged cells ("merged_cells") at every version,
// which are read and never written (normalizeNotionTableBlockMutation): each
// by the row and column of its first cell, from 0 as the table shows them,
// and by how many of either it stands over, in the order of their rows, then
// their columns, and none ([]) without one. The first cell's row gives what
// it holds, and the cells it covers read as empty ones.

// notionTableMergedCells are the merged cells of a table as it shows them:
// each clipped to the table, none that comes to one cell or lies over one
// before it (simpleTableMergeSpans is the web's).
func notionTableMergedCells(app core.App, block storedNotionBlock, width int) ([]map[string]any, error) {
	rows := []string{}
	if err := app.DB().NewQuery(`
		SELECT CASE WHEN json_valid([[content]]) THEN COALESCE(json_extract([[content]], '$.cellSpans'), '') ELSE '' END
		FROM {{leafen_blocks}} INDEXED BY [[idx_leafen_blocks_page_order]]
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:page} AND [[parent_id]] = {:table} AND [[type]] = {:row}
			AND ` + blockStandsSQL("") + `
		ORDER BY [[position]], [[id]]
	`).Bind(dbx.Params{
		"owner": block.Owner, "page": block.PageID, "table": block.ID, "row": graphBlockTypeTableRow,
	}).Column(&rows); err != nil {
		return nil, err
	}
	merged := []map[string]any{}
	// coveredTo is, for each column, the first row past the merged cells over it.
	coveredTo := make([]int, width)
	for top, raw := range rows {
		spans := []graphTableCellSpan{}
		if raw == "" || json.Unmarshal([]byte(raw), &spans) != nil {
			continue
		}
		for _, span := range spans {
			if span.Column < 0 || span.Column >= width || span.Rows < 1 || span.Columns < 1 {
				continue
			}
			tall, wide := min(span.Rows, len(rows)-top), min(span.Columns, width-span.Column)
			covered := coveredTo[span.Column : span.Column+wide]
			if tall == 1 && wide == 1 || notionTableCellsTaken(covered, top) {
				continue
			}
			for column := range covered {
				covered[column] = top + tall
			}
			merged = append(merged, map[string]any{
				"row_index": top, "column_index": span.Column, "row_span": tall, "column_span": wide,
			})
		}
	}
	return merged, nil
}

// notionTableCellsTaken reports whether a merged cell before covers one of a
// row's cells.
func notionTableCellsTaken(coveredTo []int, row int) bool {
	for _, end := range coveredTo {
		if end > row {
			return true
		}
	}
	return false
}
