package appengine

import (
	"context"
	"time"
)

// WrapUp is what a call keeps for itself, at most, of its time as it waits for
// another: for an answer from outside, or for another app's action.
const WrapUp = time.Second

// WaitsUntil is when what a call waits for from outside is over, by the ctx of
// the host call that waits. A place that doesn't answer would hold the call to
// its very end, and the module would hear nothing: not why, and with no time
// left to keep that the place is down or to tell its person. So the wait is
// over a little before the call is: by WrapUp, or a tenth of what is left of
// it where that is less, so that one near its end still asks. False where the
// ctx knows no end.
func WaitsUntil(ctx context.Context) (time.Time, bool) {
	ends, has := ctx.Deadline()
	if call, is := ctx.Value(longerKey{}).(*longer); is {
		if own := call.until(0); !has || own.Before(ends) {
			ends, has = own, true
		}
	}
	return ends.Add(-min(WrapUp, max(time.Until(ends), 0)/10)), has
}

// Waiting is ctx, over when WaitsUntil says.
func Waiting(ctx context.Context) (context.Context, context.CancelFunc) {
	until, has := WaitsUntil(ctx)
	if !has {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, until)
}
