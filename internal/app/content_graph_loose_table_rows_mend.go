package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// Rows an earlier version left outside a table (content_graph_loose_table_rows.go)
// go back in one: those one after another under the same block in a table of
// their own, standing where the first of them did, as wide as the widest,
// the shorter filled with empty cells. Each keeps its ID, its words and its
// last edit, so what names it still does, and nothing is taken away: a table
// left empty where they were may be one its person emptied, and stays. What
// brings back blocks as they were stored, from before rows were refused
// outside a table, puts them in one too: a version, a trash entry
// (settleStoredBlocks), a workspace's file (settleImportedTableRows).

type looseTableRow struct {
	ID          string `db:"id"`
	Owner       string `db:"owner"`
	WorkspaceID string `db:"workspace_id"`
	PageID      string `db:"page_id"`
	ParentID    string `db:"parent_id"`
}

// loadLooseTableRows are the rows of the pages standing outside a table, page
// by page and under one block after another.
func loadLooseTableRows(app core.App, pageIDs []string) ([]looseTableRow, error) {
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	rows := []looseTableRow{}
	err = app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[owner]], [[row]].[[workspace_id]], [[row]].[[page_id]], [[row]].[[parent_id]]
		FROM json_each({:pages}) AS [[page]] CROSS JOIN {{leafen_blocks}} AS [[row]] INDEXED BY [[idx_leafen_blocks_search_projection]]
			ON [[row]].[[page_id]] = [[page]].[[value]] AND [[row]].[[type]] = {:row}
		WHERE NOT EXISTS (
			SELECT 1 FROM {{leafen_blocks}} AS [[holder]]
			WHERE [[holder]].[[id]] = [[row]].[[parent_id]] AND [[holder]].[[page_id]] = [[row]].[[page_id]] AND [[holder]].[[type]] = {:table}
		)
		ORDER BY [[row]].[[page_id]], [[row]].[[parent_id]], [[row]].[[id]]
	`).Bind(dbx.Params{"pages": string(encoded), "row": graphBlockTypeTableRow, "table": graphBlockTypeTable}).All(&rows)
	return rows, err
}

// looseTableRowRun is rows one after another under a block, to go in one
// table after the block before, "" for first.
type looseTableRowRun struct {
	ParentID, Before string
	IDs              []string
}

// looseTableRowRuns reads a page's rows outside a table as the tables to
// make of them, in the page's order. A row under a block that is gone or
// takes no table stays as it is, and rows of different suggestions go in
// tables apart, each taken or refused with its own.
func looseTableRowRuns(batch *structuralMutationBatch, metadata *structuralMetadataView, rows []looseTableRow) ([]looseTableRowRun, error) {
	loose, parents := map[string]bool{}, []string{}
	for _, row := range rows {
		loose[row.ID] = true
		if len(parents) == 0 || parents[len(parents)-1] != row.ParentID {
			parents = append(parents, row.ParentID)
		}
	}
	runs := []looseTableRowRun{}
	for _, parentID := range parents {
		if parentID != "" {
			parent, exists, err := metadata.get(parentID)
			if err != nil {
				return nil, err
			}
			if !exists || slices.Contains([]string{graphBlockTypeColumnList, graphBlockTypeTab, graphBlockTypeTableRow}, parent.Type) {
				continue
			}
		}
		order, err := structuralOrder(batch.doc, parentID)
		if err != nil {
			return nil, err
		}
		before, running, suggested := "", false, ""
		for _, id := range order {
			if !loose[id] {
				before, running = id, false
				continue
			}
			row, exists, err := metadata.get(id)
			if err != nil {
				return nil, err
			}
			if !exists {
				return nil, graphStructureAuthorityError()
			}
			suggestion, _ := row.Content[graphBlockSuggestionKey].(string)
			if !running || suggestion != suggested {
				runs = append(runs, looseTableRowRun{ParentID: parentID, Before: before})
				running, suggested = true, suggestion
			}
			run := &runs[len(runs)-1]
			run.IDs = append(run.IDs, id)
			before = id
		}
	}
	return runs, nil
}

// putLooseTableRowsOfPageInTables puts a page's rows standing outside a table
// in tables, and says how many it made. Nothing is written of a page whose
// structure doesn't read: its error is errLooseTableRowsUnread.
func putLooseTableRowsOfPageInTables(app core.App, rows []looseTableRow) (int, error) {
	page := rows[0]
	batch, err := loadStructuralMutationBatch(app, page.PageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return 0, looseTableRowsUnread(err)
	}
	metadata := newStructuralMetadataView(batch.doc)
	runs, err := looseTableRowRuns(batch, metadata, rows)
	if err != nil || len(runs) == 0 {
		return 0, looseTableRowsUnread(err)
	}
	// The table a run before made holds the block the next goes after.
	standing := map[string]string{}
	for _, run := range runs {
		if table, moved := standing[run.Before]; moved {
			run.Before = table
		}
		table, err := putTableRowsInTable(app, batch, metadata, page, run)
		if err != nil {
			return 0, err
		}
		standing[run.IDs[len(run.IDs)-1]] = table
	}
	if err := saveServerStructuralBatch(app, page.Owner, page.PageID, page.Owner, "loose-table-rows", batch, nil); err != nil {
		return 0, err
	}
	// Its history keeps the page as it stood before, and as it now stands.
	return len(runs), recordPageHistoryRewrite(app, page.PageID, page.Owner, true)
}

var errLooseTableRowsUnread = errors.New("the page's structure doesn't read")

func looseTableRowsUnread(err error) error {
	if err == nil || storageFailure(err) {
		return err
	}
	return fmt.Errorf("%w: %w", errLooseTableRowsUnread, err)
}

// putTableRowsInTable makes the run's table where its first row stands and
// puts the rows in it, in their order, and names it. The table is their
// makers': made when the first of them was and last edited as the last was.
func putTableRowsInTable(
	app core.App, batch *structuralMutationBatch, metadata *structuralMetadataView, page looseTableRow, run looseTableRowRun,
) (string, error) {
	ids, before := run.IDs, run.Before
	width, suggestion, contents := 1, "", make([]map[string]any, len(ids))
	for index, id := range ids {
		row, _, err := metadata.get(id)
		if err != nil {
			return "", err
		}
		contents[index] = row.Content
		cells, _ := row.Content["cells"].([]any)
		width = max(width, len(cells))
		suggestion, _ = row.Content[graphBlockSuggestionKey].(string)
	}
	held, err := json.Marshal(graphTableBlockContent{TableWidth: width})
	if err == nil && suggestion != "" {
		held, err = withGraphBlockSuggestion(held, suggestion)
	}
	if err != nil {
		return "", err
	}
	table := &graphBlock{ID: uuid.NewString(), ParentID: &run.ParentID, Type: graphBlockTypeTable, Content: held}
	starts := map[string]struct{}{ids[0]: {}}
	if before == "" {
		starts[table.ID] = struct{}{}
	} else {
		table.AfterID = &before
	}
	operations := []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: table}}
	for index, id := range ids {
		content := make(map[string]any, len(contents[index])+1)
		for key, value := range contents[index] {
			content[key] = value
		}
		cells, _ := content["cells"].([]any)
		for cells = cells[:len(cells):len(cells)]; len(cells) < width; {
			cells = append(cells, []any{})
		}
		content["cells"] = cells
		encoded, err := json.Marshal(content)
		if err != nil {
			return "", err
		}
		row := &graphBlock{ID: id, ParentID: &table.ID, Type: graphBlockTypeTableRow, Content: encoded}
		if index > 0 {
			row.AfterID = &ids[index-1]
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: row})
	}
	edits, err := loadBlockEdits(app, page.Owner, page.PageID, ids)
	if err != nil {
		return "", err
	}
	if _, err := applyStructuralGraphMutation(
		app, batch.doc, page.Owner, page.WorkspaceID, page.PageID, page.Owner, operations, false, starts,
	); err != nil {
		return "", err
	}
	if err := keepBlockEdits(app, page.Owner, page.PageID, edits); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return "", err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_blocks}} SET ([[created_by]], [[created]]) = (
				SELECT [[created_by]], [[created]] FROM {{leafen_blocks}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
				ORDER BY [[created]], [[position]] LIMIT 1
			), ([[last_edited_by]], [[updated]]) = (
				SELECT [[last_edited_by]], [[updated]] FROM {{leafen_blocks}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
				ORDER BY [[updated]] DESC, [[position]] DESC LIMIT 1
			)
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[id]] = {:id}
	`).Bind(dbx.Params{"ids": string(encoded), "owner": page.Owner, "pageId": page.PageID, "id": table.ID}).Execute()
	return table.ID, err
}

// settleImportedTableRows puts the rows a workspace's file brought to the
// pages outside a table in tables, all of their pages being in: a page comes
// in parts, and a row's part names the one before it.
func settleImportedTableRows(app core.App, pageIDs []string) error {
	rows, err := loadLooseTableRows(app, pageIDs)
	if err != nil {
		return err
	}
	_, _, err = putLooseTableRowsInTables(app, rows)
	return err
}

// putLooseTableRowsInTables puts the rows of some pages in tables, a page at
// a time, and says how many pages and tables. A page whose structure doesn't
// read keeps them, told in the log.
func putLooseTableRowsInTables(app core.App, rows []looseTableRow) (pages, tables int, err error) {
	for start := 0; start < len(rows); {
		end := start + 1
		for end < len(rows) && rows[end].PageID == rows[start].PageID {
			end++
		}
		made, err := putLooseTableRowsOfPageInTables(app, rows[start:end])
		switch {
		case errors.Is(err, errLooseTableRowsUnread):
			app.Logger().Warn("leafen table rows outside a table not put in one", "page", rows[start].PageID, "error", err)
		case err != nil:
			return pages, tables, fmt.Errorf("table rows outside a table on page %s: %w", rows[start].PageID, err)
		case made > 0:
			pages, tables = pages+1, tables+made
		}
		start = end
	}
	return pages, tables, nil
}

// bringLooseTableRowsIntoTables puts a page's rows standing outside a table in
// tables, after what brought them back has been kept: a page it can't settle
// keeps them, told in the log, as nothing it brought back is lost.
func (p *pocketBaseYgoPersistence) bringLooseTableRowsIntoTables(pageID string) {
	err := p.app.RunInTransaction(func(txApp core.App) error {
		rows, err := loadLooseTableRows(txApp, []string{pageID})
		if err != nil {
			return err
		}
		_, _, err = putLooseTableRowsInTables(txApp, rows)
		return err
	})
	if err != nil {
		p.app.Logger().Warn("leafen table rows outside a table not put in one", "page", pageID, "error", err)
	}
}
