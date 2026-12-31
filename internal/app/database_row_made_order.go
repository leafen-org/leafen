package app

import (
	"encoding/json"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row's created (leafen_database_rows) is its place in the order rows were
// made, written as a time; it is not when the row was made. Each row takes a
// place of its own, so the rows of one change — a CSV's import or merge, an
// export's database, pasted or copied rows — show newest first in its
// reverse order (rows merged from a CSV show in its reverse order where a
// view has not placed them, and a new view of a CSV's database shows its
// rows last first), not in the order of their IDs. A thousand rows made in
// half a second take a thousand milliseconds, so the last ones' places, and
// those of rows made anywhere on the server right after, are ahead of the
// clock: by half a second here, by more the more rows come at once.
//
// When a row was made is its page's created (leafen_database_row_pages),
// never ahead of the clock. What asks when a row was made — whether a
// filter's day holds it, whether an automation was there before it, whether a
// version had it — reads that. So does a sort by it: the rows of one change
// were made at one time, and stay in their view's own order whichever way it
// runs. What puts rows newest first, on a screen too, which orders the rows
// it holds by the createdAt it is given, reads the row's. Both are the same
// for a row that came with a time of its own: an import's, a move's, and an
// archive's but where it shares that time with others
// (workspace_import_archive_row_places.go). Rows made before the two were told apart have their place as both,
// so a reader of old records still can't take one for a time to the second
// (page_history_rows_then.go).
//
// Read as a time, the place had a version lack the rows its own change made
// and its restore send them to the trash, and an automation made right after
// a paste take an edit of a pasted row for part of its adding, and never run.

// databaseRowMadeOrder is the last place a row took.
var databaseRowMadeOrder struct {
	sync.Mutex
	last int64
}

// nextDatabaseRowMadeOrder is the place of a row made at now: now, or the one
// after the row made before it when that one took now or later.
func nextDatabaseRowMadeOrder(now int64) int64 {
	databaseRowMadeOrder.Lock()
	defer databaseRowMadeOrder.Unlock()
	at := max(now, databaseRowMadeOrder.last+1)
	databaseRowMadeOrder.last = at
	return at
}

// settleDatabaseRowMadeTimes writes when rows made at now were made, and so
// last changed, on their pages, for those whose place is ahead of it: a row's
// page is made with it, taking its place as both times
// (leafen_database_row_page_insert). A last change ahead of the clock had an
// edit right after it read as older, passed by whoever asks what changed
// since they last looked.
func settleDatabaseRowMadeTimes(app core.App, rowIDs []string, now int64) error {
	if len(rowIDs) == 0 {
		return nil
	}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_database_row_pages}} SET [[created]] = {:now}, [[updated]] = MIN([[updated]], {:now})
		WHERE [[row_id]] IN (SELECT [[value]] FROM json_each({:rows})) AND [[created]] > {:now}
	`).Bind(dbx.Params{"rows": string(encoded), "now": now}).Execute()
	return err
}
