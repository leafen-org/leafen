package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A simple table's rows are lines of its page's search text where they
// stand, beside its sub-pages' and databases' (searchPageChildLines): each
// row its cells' words between bars, so a page is found by a word in a cell
// and shows the row holding it as its line, its row block the one the
// result opens at ("oat milk" finds it by "| w2978tabcell oat milk on
// request | w2978tabtwo |", its header row "| w2978headcell | Price |" a
// line of its own). A row without words is no line. A cell's mentions are read as a
// block's are: a person by their name now, a page or database without its
// words, a date in full in English (searchSpansText).

// searchTableRowLines is the lines of a page's simple table rows with words,
// by their blocks; with named, of those of the blocks alone.
func searchTableRowLines(app core.App, pageID string, named []string) (map[string]string, error) {
	only := ""
	params := dbx.Params{"pageId": pageID, "type": graphBlockTypeTableRow}
	if named != nil {
		encoded, err := json.Marshal(named)
		if err != nil {
			return nil, err
		}
		only, params["ids"] = ` AND [[block]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`, string(encoded)
	}
	rows := []struct {
		ID          string `db:"id"`
		Content     string `db:"content"`
		WorkspaceID string `db:"workspace_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[block]].[[id]], [[block]].[[content]], [[page]].[[workspace]] AS [[workspace_id]]
		FROM {{leafen_blocks}} [[block]] INDEXED BY [[idx_leafen_blocks_search_projection]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[block]].[[page_id]]
		WHERE [[block]].[[page_id]] = {:pageId} AND [[block]].[[type]] = {:type}` + only + `
	`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	lines := make(map[string]string, len(rows))
	names := map[string]string{}
	for _, row := range rows {
		content := graphTableRowBlockContent{}
		if json.Unmarshal([]byte(row.Content), &content) != nil {
			continue
		}
		if line := searchTableRowLine(app, row.WorkspaceID, content.Cells, names); line != "" {
			lines[row.ID] = line
		}
	}
	return lines, nil
}

// searchTableRowLine is a row's line: its cells' words, each between bars,
// one line however many a cell holds; none for a row without words.
func searchTableRowLine(app core.App, workspaceID string, cells [][]graphTextSpan, names map[string]string) string {
	words := make([]string, len(cells))
	said := false
	for index, cell := range cells {
		// Its words as they stand (page_suggestion_cells.go).
		words[index], _ = searchSpansText(app, workspaceID, graphTextSpansAsTheyStand(cell, false), names, nil)
		words[index] = strings.TrimSpace(searchBlockText(words[index]))
		said = said || words[index] != ""
	}
	if !said {
		return ""
	}
	return "| " + strings.Join(words, " | ") + " |"
}

// requeueSearchTableRowLines is migration 877's content: the entry of a
// page whose body holds a simple table row — a page's, a database page's or a
// template's — is made again whole, with its rows' lines, which entries made
// before left out.
func requeueSearchTableRowLines(app core.App) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE EXISTS (SELECT 1 FROM {{leafen_blocks}} [[block]] INDEXED BY [[idx_leafen_blocks_search_projection]]
			WHERE [[block]].[[page_id]] = [[entry]].[[page_id]] AND [[block]].[[type]] = {:type})
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "type": graphBlockTypeTableRow}).Execute()
	return err
}

func validateSearchTableRowLinesRequeued(app core.App) error {
	for _, table := range []string{"leafen_search_pages", "leafen_search_dirty", "leafen_blocks"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search table row lines: the table %s is missing", table)
		}
	}
	return nil
}
