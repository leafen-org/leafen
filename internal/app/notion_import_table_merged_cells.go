package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Notion's API tells a simple table's merged cells with the table
// ("merged_cells"): each by the row and the column of its first cell, and how
// many of either it stands over. Its rows are read after it, a listing at a
// time, and Leafen keeps a merged cell on the row of its first cell
// (graphTableCellSpan). A move left them out, unsaid: a heading over two
// columns came as itself and an empty cell beside it (2026-12-30, a table
// merged on Notion's screen and moved). So the table's staged source keeps
// them until its rows are read, and each row takes its own.
//
// A row an earlier run brought without them takes them in a run again, unless
// somebody has merged cells on it here since (addedNotionBundleBlock).

// notionProviderMergedCell is a merged cell as Notion's API tells it.
type notionProviderMergedCell struct {
	Row     int `json:"row_index"`
	Column  int `json:"column_index"`
	Rows    int `json:"row_span"`
	Columns int `json:"column_span"`
}

// withNotionImportTableMerged keeps a table's merged cells beside its staged
// source, for its rows to take.
func withNotionImportTableMerged(block notionProviderObject, staged []stagedNotionSource) {
	if block.Type != graphBlockTypeTable || len(block.Table.MergedCells) == 0 {
		return
	}
	for index := range staged {
		if source := &staged[index]; source.SourceID == block.ID && source.History != nil {
			history := *source.History
			history.Merged = block.Table.MergedCells
			source.History = &history
		}
	}
}

// mergeNotionImportTableRows puts a table's merged cells on the rows of it one
// listing staged, each on the row of its first cell.
func mergeNotionImportTableRows(app core.App, jobID, tableID string, staged []stagedNotionSource) error {
	if !slices.ContainsFunc(staged, func(source stagedNotionSource) bool { return source.Kind == graphBlockTypeTableRow }) {
		return nil
	}
	table, err := notionImportStagedHistory(app, jobID, tableID)
	if err != nil || len(table.Merged) == 0 {
		return err
	}
	for index := range staged {
		source := &staged[index]
		if source.Kind != graphBlockTypeTableRow || source.ParentSourceID != tableID {
			continue
		}
		content, err := parseGraphTableRowBlockContent(json.RawMessage(source.Text))
		if err != nil {
			return err
		}
		// A Leafen file's row tells its own (notion_bundle_block_settings.go).
		if content.CellSpans != nil {
			continue
		}
		for _, cell := range table.Merged {
			if cell.Row == source.Position {
				content.CellSpans = append(content.CellSpans, graphTableCellSpan{Column: cell.Column, Rows: cell.Rows, Columns: cell.Columns})
			}
		}
		slices.SortFunc(content.CellSpans, func(a, b graphTableCellSpan) int { return a.Column - b.Column })
		if len(content.CellSpans) == 0 || !validGraphTableCellSpans(content.CellSpans, len(content.Cells)) {
			continue
		}
		if err := source.tellMore(content, "cellSpans"); err != nil {
			return err
		}
	}
	return nil
}

// tellMore gives a staged table or row the content its source tells beyond
// what an earlier Leafen read of it, keeping beside it the source as that one
// took it and the keys told now (addedNotionBundleBlock).
func (source *stagedNotionSource) tellMore(content any, keys ...string) error {
	encoded, err := json.Marshal(content)
	if err != nil {
		return err
	}
	if source.History != nil {
		history := *source.History
		if history.Untold == "" {
			if history.Untold, err = notionMigrationStagedDigest(source.Text); err != nil {
				return err
			}
		}
		history.Told = append(slices.Clone(history.Told), keys...)
		source.History = &history
	}
	source.Text = string(encoded)
	return nil
}
