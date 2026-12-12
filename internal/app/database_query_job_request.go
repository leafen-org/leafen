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

// advanceDatabaseQueryJobRequest advances a query's job for a request: turn
// after turn while it is pending, the request goes on and the budget lasts.
// A caller's transaction takes one turn, as before.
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
	started := time.Now()
	for {
		turn := databaseQueryTurn{}
		err := app.RunInTransaction(func(txApp core.App) error {
			var err error
			turn, err = advanceDatabaseQueryJobTurns(txApp, principalID, pageID, canonical, rawCursor, queryHash, mentions)
			return err
		})
		if err != nil || app.IsTransactional() || turn.Response.State != databaseQueryStatePending ||
			turn.Response.NextCursor == nil || ctx.Err() != nil || time.Since(started) >= databaseQueryJobRequestBudget {
			return turn, err
		}
		rawCursor = *turn.Response.NextCursor
	}
}
