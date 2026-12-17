package app

import (
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// requeueSearchArabicLetterForms is migration 875's content: the index's
// entries made before search folded the Arabic letters written alike and the
// Hebrew and Arabic marks the Diacritic property leaves out
// (FoldLetters in internal/searchengine/fold.go) are made again — a
// page whose title or body holds Arabic or Hebrew letters, and a long page,
// whose body stands in its chunks alone — so "اسعار" finds "أسعار" there.
// A chunk whose folded text changed is written again with its page.
func requeueSearchArabicLetterForms(app core.App) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} [[entry]]
		WHERE [[entry]].[[title_folded]] GLOB {:letters} OR [[entry]].[[body_folded]] GLOB {:letters}
			OR [[entry]].[[chunked]] = 1 OR [[entry]].[[words_apart]] = 1
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{"now": time.Now().UnixMilli(), "letters": "*[\u0590-\u05ff\u0600-\u06ff\u0750-\u077f\u08a0-\u08ff]*"}).Execute()
	return err
}

func validateSearchArabicLetterFormsRequeued(app core.App) error {
	for _, table := range []string{"leafen_search_pages", "leafen_search_dirty"} {
		if !app.HasTable(table) {
			return fmt.Errorf("search Arabic letter forms: the table %s is missing", table)
		}
	}
	return nil
}
