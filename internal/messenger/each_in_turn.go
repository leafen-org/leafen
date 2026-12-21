package messenger

import (
	"context"
	"sync"
)

// eachInTurn has what is done under one name done one at a time, and what
// is done under others meanwhile, as it comes: one slow never holds up
// another's. One waiting for its turn stops waiting as soon as what it waits
// for is called off.
type eachInTurn struct {
	mu    sync.Mutex
	names map[string]*turnOf
}

// turnOf is one name's turn: free holds its token while nobody has it, and
// held counts those who have it or wait for it — the name is let go of once
// none do.
type turnOf struct {
	free chan struct{}
	held int
}

// take waits for a name's turn, until it is free or ctx ends; the func it
// answers gives the turn back.
func (each *eachInTurn) take(ctx context.Context, name string) (func(), error) {
	each.mu.Lock()
	if each.names == nil {
		each.names = map[string]*turnOf{}
	}
	turn := each.names[name]
	if turn == nil {
		turn = &turnOf{free: make(chan struct{}, 1)}
		turn.free <- struct{}{}
		each.names[name] = turn
	}
	turn.held++
	each.mu.Unlock()
	leave := func() {
		each.mu.Lock()
		defer each.mu.Unlock()
		if turn.held--; turn.held == 0 {
			delete(each.names, name)
		}
	}
	select {
	case <-turn.free:
		return func() {
			turn.free <- struct{}{}
			leave()
		}, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
