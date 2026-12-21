package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/filenames"
)

// requeueSearchFileNamesShown is migration 1019's content: the index's
// entries of a page with a file block whose name, kept before the rule every
// file name is kept by, holds what the rule takes out — a right-to-left
// override, another direction mark, a control — are made again, so the page
// is found and its line shown by the name as it shows (searchFileTexts), the
// block's name itself kept as it is. Only a name holding a character beyond
// printable ASCII is read; the indexer makes the entries in the background,
// searches answering meanwhile.
func requeueSearchFileNamesShown(app core.App) error {
	blocks := []struct {
		PageID string `db:"page_id"`
		Name   string `db:"name"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], json_extract([[content]], '$.name') AS [[name]] FROM {{leafen_blocks}}
		WHERE [[type]] = 'file' AND json_valid([[content]])
			AND json_extract([[content]], '$.name') GLOB '*[^ -~]*'
	`).All(&blocks); err != nil {
		return err
	}
	pages := []string{}
	seen := map[string]bool{}
	for _, block := range blocks {
		if !seen[block.PageID] && filenames.Kept(block.Name) != strings.TrimSpace(block.Name) {
			seen[block.PageID] = true
			pages = append(pages, block.PageID)
		}
	}
	for len(pages) > 0 {
		batch := pages[:min(len(pages), 500)]
		pages = pages[len(batch):]
		encoded, err := json.Marshal(batch)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
			SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
			WHERE [[entry]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
			ON CONFLICT ([[page_id]]) DO UPDATE SET
				[[workspace_id]] = excluded.[[workspace_id]],
				[[version]] = [[leafen_search_dirty]].[[version]] + 1,
				[[enqueued_at]] = excluded.[[enqueued_at]]
		`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "pages": string(encoded)}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

func validateSearchFileNamesShownRequeued(app core.App) error {
	for _, table := range []string{"leafen_blocks", "leafen_search_pages", "leafen_search_dirty"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search file names shown: the table %s is missing", table)
		}
	}
	return nil
}
