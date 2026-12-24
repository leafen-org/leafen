package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A turn that builds a file — an export's, a backup's — ends with one short
// write that keeps it. The database busy just then, that write alone waits and
// asks again: refused, the file would go and the next turn build it all anew,
// minutes of reading on the very disk that was too slow (jobs_settle.go tries
// such a turn again from where it was). It holds nothing while it waits, so
// other writes go on between its asks; past builtWriteWait the turn is one
// that found the database busy, as any other.

// builtWriteWait is how long the write that keeps what a turn built asks for
// the busy database, besides each ask's own wait.
const builtWriteWait = 10 * time.Minute

// keepWhatWasBuilt runs the write that keeps what a job's turn built.
func keepWhatWasBuilt(ctx context.Context, app core.App, write func(txApp core.App) error) error {
	until := time.Now().Add(builtWriteWait)
	for {
		err := app.RunInTransaction(write)
		if !isSQLiteBusyError(err) || !time.Now().Before(until) || !waitUnlessStopped(ctx, durableJobStoreRetryDelay) {
			return err
		}
	}
}
