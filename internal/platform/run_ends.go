package platform

import (
	"context"
	"time"
)

// What came of a run is kept for as long as it matters, whatever became of who
// it was made for: the request that set it going may be broken off, and the
// server's stop may cut in as the run ends. A run that ended is kept by a
// context of its own (toSettle), and one whose end can't be kept is logged
// (unsettled). A run the server's stop cut off didn't end: it is left as it
// stands, and the server says what becomes of it as it starts again
// (startSchedules, startLater, nextHook).

// settleWait is how long keeping what came of a run may take.
const settleWait = 10 * time.Second

// toSettle is what the end of a run is kept by, its own ctx cut off or not.
func toSettle(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), settleWait)
}

// unsettled logs that what came of an app's run couldn't be kept.
func unsettled(run, app string, err error) {
	panicLog.Error("leafen app's run: what came of it couldn't be kept", "service", Name, "run", run, "app", app, "error", err)
}
