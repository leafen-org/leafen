package outbound

import (
	"context"
	"time"
)

// An app that reads the web may ask for any name, and hears of one inside the
// server's network the same words as of one that is no one's (web.go). How long
// it waited would tell them apart all the same: the network's own name server
// answers for its machines at once, and has to ask further for a name no one
// has. Asked for one name after another, an app would learn what the network
// has. So both are told at the same moments: the first a step after the name was
// asked for, which most lookups of no one's name are well within, and each a
// step after the last for one that took longer. A name that leads to the
// internet waits for nothing.

// laterStep is such a step: under a second, the least time an app may give a
// call, so that it still hears why.
var laterStep = 900 * time.Millisecond

// ToldLater waits for the next of those moments since a name was asked for, or
// says that the time ran out meanwhile, for either kind of name alike.
func ToldLater(ctx context.Context, asked time.Time) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	moment := time.NewTimer(laterStep - time.Since(asked)%laterStep)
	defer moment.Stop()
	select {
	case <-moment.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
