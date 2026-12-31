package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseQueryJobRequestBudget is how long one request goes on with a
// pending query's job, a turn of databaseQueryJobTurnBudget after another,
// each in a transaction of its own: a job of many turns answered each turn
// with a request of its own, and on a network the round trips took most of
// its time (2026-11-29: a sort by a count rollup of 4,000 rows, 235 requests
// and about 30 s on NAS-class hardware 100 ms away). The write connection is
// let go between the turns, so another person's write waits for one turn at
// most, as before.
const databaseQueryJobRequestBudget = 400 * time.Millisecond

// databaseQueryJobRestarts is how many times one request begins a query's
// job again after a change made it stale.
const databaseQueryJobRestarts = databaseQueryOffLaneMisses

// advanceDatabaseQueryJobRequest advances a query's job for a request: turn
// after turn while it is pending, the request goes on and the budget lasts,
// reading what a turn asks for between them (database_query_off_lane.go). A
// job this request began that a change makes stale is begun again, as its
// asker would begin it: no more than databaseQueryJobRestarts times. A
// caller's transaction takes one turn, as before, and reads all of it there.
func advanceDatabaseQueryJobRequest(
	ctx context.Context,
	app core.App,
	principalID string,
	pageID string,
	canonical databaseQueryRequest,
	rawCursor string,
	queryHash string,
	mentions databaseQueryMentions,
) (databaseQueryTurn, error) {
	started, first, restarts := time.Now(), rawCursor, 0
	var offLane *databaseQueryOffLane
	if !app.IsTransactional() {
		offLane = &databaseQueryOffLane{}
	}
	for {
		turn := databaseQueryTurn{}
		err := readInTransaction(app, func(txApp core.App) error {
			var err error
			turn, err = advanceDatabaseQueryJobTurns(txApp, principalID, pageID, canonical, rawCursor, queryHash, mentions, offLane)
			return err
		})
		if isDatabaseQueryCursorInvalid(err) && rawCursor != first && !databaseQueryCursorNamesJob(first) &&
			restarts < databaseQueryJobRestarts && ctx.Err() == nil {
			rawCursor = first
			restarts++
			continue
		}
		if err != nil || app.IsTransactional() || turn.Response.State != databaseQueryStatePending ||
			turn.Response.NextCursor == nil || ctx.Err() != nil ||
			time.Since(started) >= databaseQueryJobRequestBudget && !offLane.asksFirst() {
			return turn, err
		}
		rawCursor = *turn.Response.NextCursor
		if offLane.isAsked() {
			if err := offLane.read(ctx, app, principalID, pageID, canonical, rawCursor, queryHash, mentions); err != nil {
				return turn, err
			}
		}
	}
}

// databaseQueryCursorNamesJob reports a cursor a job of an earlier request gave.
func databaseQueryCursorNamesJob(rawCursor string) bool {
	if rawCursor == "" {
		return false
	}
	cursor, err := decodeDatabaseQueryCursor(rawCursor)
	return err != nil || cursor.JobID != ""
}
