package app

import (
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// What a run again writes of when a page, a row, a database or a block was
// made and last changed, and by whom: nothing where the source didn't change
// it since the run that gave it its history, so what happened to it in Leafen
// since stays. When it was made never changes: a tool's next bundle is all
// made as it is put in, and taking its times made every page of an export
// brought in twice read as made and changed just then.

// notionMigrationHistoryRecord is a table whose records take a source's
// history, with the record's own times.
type notionMigrationHistoryRecord struct {
	table, key string
	// The times are PocketBase's, not milliseconds.
	dates bool
}

var (
	notionMigrationPageHistory     = notionMigrationHistoryRecord{table: pagesCollection, key: "id", dates: true}
	notionMigrationRowHistory      = notionMigrationHistoryRecord{table: "leafen_database_row_pages", key: "row_id"}
	notionMigrationDatabaseHistory = notionMigrationHistoryRecord{table: "leafen_data_sources", key: "id"}
	notionMigrationBlockHistory    = notionMigrationHistoryRecord{table: "leafen_blocks", key: "id"}
)

// notionMigrationHistoryToGive says whether a run gives a record its source's
// history, and when it was made then: as the source says for one no finished
// run gave its history yet, and as it stands for one that has it.
func notionMigrationHistoryToGive(
	app core.App, job storedJob, payload notionImportJobPayload, record notionMigrationHistoryRecord, id string, created, edited time.Time,
) (time.Time, bool, error) {
	before := payload.lastDone()
	if payload.MigrationRerunSince <= 0 || before <= 0 {
		return created, true, nil
	}
	made, changed, found, err := record.times(app, id)
	if err != nil || !found {
		return created, false, err
	}
	// A record made since that run began hasn't had its history yet.
	if made.UnixMilli() >= before {
		return created, true, nil
	}
	if !created.IsZero() {
		created = made
	}
	if !notionMigrationEditedSince(edited, before) {
		return created, false, nil
	}
	// One changed in the minute that run began may have changed before it: the
	// record then stands as the source left it, or as someone changed it here
	// since. If it changed after, the record stands at an earlier time, or this
	// run has just written what changed.
	return created, edited.UnixMilli() >= before || changed.Before(edited) || changed.UnixMilli() >= job.Created, nil
}

// notionMigrationCameSince says whether a row came after the last finished
// run began, so no run gave it its history yet. Its page record alone tells,
// and only until it takes the source's times: the row itself has the time its
// source made it from when it is put in, and read by that a row made long
// before that run — of a database added to the move, or back from the
// source's trash — stood as edited when it came.
func notionMigrationCameSince(app core.App, payload notionImportJobPayload, rowID string) (bool, error) {
	before := payload.lastDone()
	if payload.MigrationRerunSince <= 0 || before <= 0 {
		return false, nil
	}
	came, _, found, err := notionMigrationPageHistory.times(app, rowID)
	return found && came.UnixMilli() >= before, err
}

func (record notionMigrationHistoryRecord) times(app core.App, id string) (made, changed time.Time, found bool, err error) {
	query := app.DB().NewQuery(`SELECT [[created]], [[updated]] FROM {{` + record.table + `}} WHERE [[` + record.key + `]] = {:id}`).
		Bind(dbx.Params{"id": id})
	if record.dates {
		var created, updated string
		if err = query.Row(&created, &updated); err == nil {
			first, _ := types.ParseDateTime(created)
			last, _ := types.ParseDateTime(updated)
			return first.Time(), last.Time(), true, nil
		}
	} else {
		var created, updated int64
		if err = query.Row(&created, &updated); err == nil {
			return time.UnixMilli(created), time.UnixMilli(updated), true, nil
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return time.Time{}, time.Time{}, false, err
}
