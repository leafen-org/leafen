package app

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// requeueSearchHangulRuns is migration 874's content: the index's entries
// made before a run of Hangul went on across the spaces between its letters
// (internal/searchengine/words.go) are made again — a page whose title or body
// holds Hangul, and a long page, whose body stands in its chunks alone — so a
// word typed joined ("주거불평등") finds the words written spaced there. Their
// chunks are written again, as the rule their grams were made by is part of
// what a chunk is known by (searchChunkGramsRule).
func requeueSearchHangulRuns(app core.App) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE [[entry]].[[title_folded]] GLOB {:hangul} OR [[entry]].[[body_folded]] GLOB {:hangul}
			OR [[entry]].[[chunked]] = 1 OR [[entry]].[[words_apart]] = 1
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "hangul": "*[가-힣ᄀ-ᇿㄱ-ㆎ]*"}).Execute()
	return err
}

func validateSearchHangulRunsRequeued(app core.App) error {
	for _, table := range []string{"leafen_search_pages", "leafen_search_dirty"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search hangul runs: the table %s is missing", table)
		}
	}
	return nil
}
