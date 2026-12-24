package appengine

import (
	"context"
	"time"
)

// A host call that carries much — a file on its way from outside — may ask for
// more of the clock than its call has (Longer): the call then lasts up to
// longestCall, the most any that isn't long does, counted from where its own
// time is. Every clock that would end it goes by the new time: the host calls'
// own (hostsWithin), the parent's (Child.Run) and the child's, which is told at
// once, as its module waits for this very answer meanwhile.

type longerKey struct{}

// longer is what a host call's ctx knows of its call's time.
type longer struct {
	// under is the call's own ctx, without the end of its time.
	under context.Context
	// until has the call end so long after it began, and answers when that is.
	until func(lasts time.Duration) time.Time
}

func withLonger(ctx, under context.Context, until func(lasts time.Duration) time.Time) context.Context {
	return context.WithValue(ctx, longerKey{}, &longer{under: under, until: until})
}

// Longer has the call a host function's ctx is of last so long, or longestCall
// where that is less, and answers the ctx to go on with, which ends with it.
// A call that has as long already, and a long call, stay as they are.
func Longer(ctx context.Context, lasts time.Duration) (context.Context, context.CancelFunc) {
	call, is := ctx.Value(longerKey{}).(*longer)
	if !is {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(call.under, call.until(min(lasts, longestCall)))
}
