package app

import (
	"encoding/json"
	"maps"
	"slices"
)

// How many cells the rows a window sends have, and the tables they go in
// (content_graph_loose_table_rows_sent.go): a row in a table has as many as
// the table is wide, and one held bare has its own.

// readNewRowOfTable gives a row a window adds to a table a cell for each
// column the table has by now, and tells whether it did: refused for a column
// added or deleted elsewhere while the window was offline, or as the row was
// added, the row was gone with the words in it. One with words in a cell past
// the table's last column is refused as it came.
func (r *looseTableRowsSent) readNewRowOfTable(operation graphOperation, rowID, tableID string, afterID *string) (bool, error) {
	if _, sent := r.placed[tableID]; sent {
		return false, nil // the change makes the table as wide as its rows
	}
	width, err := r.width(tableID)
	if err != nil {
		return false, err
	}
	if len(tableRowCells(operation.Block.Content)) == width {
		return false, nil
	}
	if content, err := tableRowContentAsWide(operation.Block.Content, width); err != nil || len(tableRowCells(content)) != width {
		return false, err
	}
	r.changed = true
	return true, r.putRow(operation, rowID, tableID, afterID, false)
}

// widthOfRun is how many cells the widest has of the rows sent one after
// another from here on.
func (r *looseTableRowsSent) widthOfRun() int {
	width, before := 1, ""
	for _, operation := range r.asked[r.at:] {
		block := operation.Block
		if operation.Kind != graphOperationKindUpsertBlock || block.Type != graphBlockTypeTableRow || before != "" && graphOptionalID(block.AfterID) != before {
			break
		}
		width, before = max(width, len(tableRowCells(block.Content))), block.ID
	}
	return width
}

// withCellsJoined is a row's change that leaves it more or fewer cells than
// its writer read — two bare rows joined into one, or parted again — as one
// of the row in its table: with empty cells to the table's width, or the
// table made as wide as the row. One whose cells changed elsewhere since
// stays as it came, and is refused as changed (mergeGraphBlockCells).
func (r *looseTableRowsSent) withCellsJoined(operation graphOperation, tableID string, stored map[string]any) (graphOperation, error) {
	base, next := map[string]any{}, map[string]any{}
	if json.Unmarshal(operation.Block.BaseContent, &base) != nil || json.Unmarshal(operation.Block.Content, &next) != nil {
		return operation, nil // refused as it came
	}
	read, _ := graphBlockContentAsKept(graphBlockTypeTableRow, base)["cells"].([]any)
	cells, _ := next["cells"].([]any)
	held, _ := stored["cells"].([]any)
	if len(read) == len(cells) || len(read) > len(held) {
		return operation, nil
	}
	for index, cell := range held {
		if index < len(read) && !graphViewValuesEqual(cell, read[index]) || index >= len(read) && !graphValueHoldsNothing(cell) {
			return operation, nil
		}
	}
	width, err := r.width(tableID)
	if err != nil {
		return operation, err
	}
	if len(cells) > width {
		if err := r.widen(tableID, len(cells)); err != nil {
			return operation, err
		}
	}
	for cells = cells[:len(cells):len(cells)]; len(cells) < width; {
		cells = append(cells, []any{})
	}
	next["cells"], base["cells"] = cells, held
	block := *operation.Block
	if block.Content, err = json.Marshal(next); err != nil {
		return operation, err
	}
	if block.BaseContent, err = json.Marshal(base); err != nil {
		return operation, err
	}
	operation.Block = &block
	return operation, nil
}

// widen makes a table wider, with empty cells at the end of its rows but
// those the change names itself: one it deletes, or writes as wide.
func (r *looseTableRowsSent) widen(tableID string, width int) error {
	put := func(id string, block structuralBlockMetadata) {
		content, _ := json.Marshal(block.Content) // read as JSON
		r.sent = append(r.sent, placedAfter(graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{ID: id, Type: block.Type, Content: content}}, block.ParentID, nil))
	}
	table, exists, err := r.metadata.get(tableID)
	if err != nil || !exists {
		return err // one the change makes is refused with a row wider than it
	}
	table.Content = maps.Clone(table.Content)
	table.Content["tableWidth"] = width
	put(tableID, table)
	r.widths[tableID] = width
	rows, err := r.order(tableID)
	if err != nil {
		return err
	}
	named := map[string]bool{}
	for _, operation := range r.asked {
		switch operation.Kind {
		case graphOperationKindUpsertBlock:
			named[operation.Block.ID] = true
		case graphOperationKindDeleteBlock:
			named[operation.Deletion.BlockID] = true
		}
	}
	for _, id := range rows {
		if named[id] {
			continue
		}
		row, exists, err := r.metadata.get(id)
		if err != nil {
			return err
		}
		if !exists {
			return graphStructureAuthorityError()
		}
		cells, _ := row.Content["cells"].([]any)
		for cells = cells[:len(cells):len(cells)]; len(cells) < width; {
			cells = append(cells, []any{})
		}
		row.Content = maps.Clone(row.Content)
		row.Content["cells"] = cells
		put(id, row)
	}
	return nil
}

// width is how many columns a table has, as the change so far leaves it.
func (r *looseTableRowsSent) width(tableID string) (int, error) {
	if width, made := r.widths[tableID]; made {
		return width, nil
	}
	table, _, err := r.metadata.get(tableID)
	width, _ := notionIntegerContentValue(table.Content["tableWidth"])
	return width, err
}

func tableRowCells(content json.RawMessage) []json.RawMessage {
	held := struct {
		Cells []json.RawMessage `json:"cells"`
	}{}
	_ = json.Unmarshal(content, &held)
	return held.Cells
}

// tableRowContentAsWide is a row's content with as many cells as the width,
// empty ones added at its end or left out there; one with words past it stays
// as it is, to be refused.
func tableRowContentAsWide(content json.RawMessage, width int) (json.RawMessage, error) {
	cells := tableRowCells(content)
	if len(cells) == width || len(cells) > width && slices.ContainsFunc(cells[width:], func(cell json.RawMessage) bool { return string(cell) != "[]" }) {
		return content, nil
	}
	held := map[string]json.RawMessage{}
	if err := json.Unmarshal(content, &held); err != nil {
		return content, nil // refused as it came
	}
	for cells = cells[:min(len(cells), width)]; len(cells) < width; {
		cells = append(cells, json.RawMessage(`[]`))
	}
	var err error
	if held["cells"], err = json.Marshal(cells); err != nil {
		return nil, err
	}
	return json.Marshal(held)
}
