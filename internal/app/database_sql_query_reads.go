package app

import (
	"context"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent's SQL query reads every item it takes in (read_log.go), and is
// read by whom its results are given to: they are kept for a while and given
// again to the person's same query, through another connection too, which the
// log had no line of while the items were noted as they were taken in.

const (
	databaseSQLReadersStoreKey = "leafen.databaseSQLReaders"
	// Past these the server forgets who had which results: a later window of
	// one counts its items once more.
	databaseSQLReadersMost = 4096
)

// databaseSQLReaders are the connections each query's results were given to,
// from the first window, for a later window of them not to count again.
type databaseSQLReaders struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

// note says whether a window from a place on is a reading of its own: the
// first is, and a later one given to a connection that hadn't the first.
func (readers *databaseSQLReaders) note(reading string, from int) bool {
	readers.mu.Lock()
	defer readers.mu.Unlock()
	_, seen := readers.seen[reading]
	if len(readers.seen) >= databaseSQLReadersMost {
		clear(readers.seen)
	}
	readers.seen[reading] = struct{}{}
	return from == 0 || !seen
}

// recordDatabaseSQLReads records the items a query took in as read through
// the connection its results are given to.
func recordDatabaseSQLReads(ctx context.Context, app core.App, authority mcpAuthority, job storedDatabaseSQLQueryJob, from int) {
	if !readLogRecording(app) {
		return
	}
	readers := app.Store().GetOrSet(databaseSQLReadersStoreKey, func() any {
		return &databaseSQLReaders{seen: map[string]struct{}{}}
	}).(*databaseSQLReaders)
	if !readers.note(job.ID+" "+authority.ConnectionID, from) {
		return
	}
	ids := []string{}
	if err := queryColumn(app.ConcurrentDB().NewQuery(`SELECT [[row_id]] FROM {{leafen_database_sql_query_rows}} WHERE [[job_id]] = {:jobId}`).
		Bind(dbx.Params{"jobId": job.ID}).WithContext(context.WithoutCancel(ctx)), &ids); err != nil {
		app.Logger().Warn("leafen read log: a query's reads not recorded", "job", job.ID, "error", err)
		return
	}
	reads := make([]contentRead, 0, len(ids))
	for _, id := range ids {
		reads = append(reads, contentRead{Kind: "row", ID: id, How: contentReadList})
	}
	recordMCPReads(app, authority, job.WorkspaceID, reads)
}
