package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The trash retention runner finds a deletion it began and hasn't finished
// by the start of its request, "trash-retention:"
// (pageTrashRetentionRequestPrefix), at each of its turns. A page's
// deletion job stays once completed, as its receipt, until its workspace
// goes, so the jobs grow with every page deleted for good on the server.
// Told by substr(), which no index serves, the runner read every one of them
// each turn; told as the range of requests that start so, an index of the
// pending jobs' requests (982) reads the pending ones that start so only. As
// for the deletion jobs of databases (block_trash_retention_jobs.go), the
// index keys the status before the request, so a database without
// statistics takes it too.

const pageTrashRetentionJobsIndex = "idx_leafen_page_permanent_delete_pending_request"

// requestStartRange is the range of requests that start with start, in the
// text's byte order: from start up to, not taking, start with its last byte
// the next one ("trash-retention:" up to "trash-retention;"). An index of
// the requests reads that range alone, where a function of the request, or
// LIKE, which reads either case alike, reads every request. Each start a
// job's request is found by here ends in ":", a byte with a next one.
func requestStartRange(start string) (from, to string) {
	last := len(start) - 1
	return start, start[:last] + string([]byte{start[last] + 1})
}

// ensureNativePageTrashRetentionJobsSchema indexes the pending page
// deletion jobs by their request.
func ensureNativePageTrashRetentionJobsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE INDEX IF NOT EXISTS [[` + pageTrashRetentionJobsIndex + `]]
		ON {{leafen_page_permanent_delete_jobs}} ([[status]], [[request_id]]) WHERE [[status]] = 'pending'`,
	).Execute(); err != nil {
		return err
	}
	return validateNativePageTrashRetentionJobsSchema(app)
}

func validateNativePageTrashRetentionJobsSchema(app core.App) error {
	var index string
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] = {:name}`).
		Bind(dbx.Params{"name": pageTrashRetentionJobsIndex}).Row(&index); err != nil {
		return fmt.Errorf("%s: index %s: %w", errorCodeSchemaMigrationHistoryInvalid, pageTrashRetentionJobsIndex, err)
	}
	if !strings.Contains(index, "`leafen_page_permanent_delete_jobs` (`status`, `request_id`)") ||
		!strings.Contains(index, "WHERE `status` = 'pending'") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": index " + pageTrashRetentionJobsIndex +
			" doesn't key the pending page deletions' requests")
	}
	return nil
}
