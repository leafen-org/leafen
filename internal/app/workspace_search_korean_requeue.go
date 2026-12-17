package app

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// requeueSearchKoreanMorphemes is migration 935's content: the index's
// entries holding Hangul, made before the index held the morphemes of words
// of Korean (internal/searchengine/korean.go), are made again — a page whose
// title, body or one of whose chunks holds a syllable of Hangul — so a word
// is found by its morphemes in what was written before too. Their chunks are
// written again, as the rule their grams were made by is part of what a
// chunk is known by (searchChunkGramsRule). The indexer makes them in the
// background, a window at a time, searches answering meanwhile.
func requeueSearchKoreanMorphemes(app core.App) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE [[entry]].[[title_folded]] GLOB {:hangul} OR [[entry]].[[body_folded]] GLOB {:hangul}
			OR [[entry]].[[page_id]] IN (SELECT [[chunk]].[[page_id]] FROM {{leafen_search_chunks}} [[chunk]] WHERE [[chunk]].[[body_folded]] GLOB {:hangul})
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "hangul": "*[가-힣]*"}).Execute()
	return err
}

func validateSearchKoreanMorphemesRequeued(app core.App) error {
	for _, table := range []string{"leafen_search_pages", "leafen_search_chunks", "leafen_search_dirty"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search korean morphemes: the table %s is missing", table)
		}
	}
	return nil
}
