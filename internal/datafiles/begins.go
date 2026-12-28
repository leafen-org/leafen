package datafiles

import (
	"context"
	"sync"
)

// What a service does by itself — its loops, what it sends — begins as its
// file opens (Opening), but where the server has something to do for the
// service first: one turned on while the server serves begins once it is open
// to people (Wake), and one a start opens that is yet to hear what happened to
// accounts while it was off once it has heard (BeginLater).

type beginsKey struct{}

// beginningBy is ctx for opening files whose work waits until begun closes.
func beginningBy(ctx context.Context, begun <-chan struct{}) context.Context {
	return context.WithValue(ctx, beginsKey{}, begun)
}

// beginsBy is what an opening made by ctx waits for before its work begins:
// nothing, but for one that begins later.
func beginsBy(ctx context.Context) <-chan struct{} {
	if begun, ok := ctx.Value(beginsKey{}).(<-chan struct{}); ok {
		return begun
	}
	return already
}

var beginning struct {
	sync.Mutex
	later map[string]chan struct{}
}

// BeginLater names the services whose work waits, once a start opened their
// files (Upgrade), until BeginNow; every other's begins at once. The server
// says it anew before each start's Upgrade.
func BeginLater(services []string) {
	beginning.Lock()
	defer beginning.Unlock()
	beginning.later = map[string]chan struct{}{}
	for _, service := range services {
		beginning.later[service] = make(chan struct{})
	}
}

// BeginNow has the work of a service that waited begin.
func BeginNow(service string) {
	beginning.Lock()
	defer beginning.Unlock()
	if begun, waits := beginning.later[service]; waits {
		close(begun)
		delete(beginning.later, service)
	}
}

// startOpens is ctx for a start's opening of a service's file.
func startOpens(ctx context.Context, service string) context.Context {
	beginning.Lock()
	defer beginning.Unlock()
	if begun, waits := beginning.later[service]; waits {
		return beginningBy(ctx, begun)
	}
	return ctx
}
