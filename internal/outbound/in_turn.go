package outbound

import (
	"context"
	"sync"
)

// InTurn has what is done under one name done one at a time, and what is done
// under others meanwhile, as it comes: a login renewed at a slow service holds
// up no other's. Services that turn their refresh tokens over take each once,
// so two renewals of one login at once would end it. The zero InTurn is ready.
type InTurn struct {
	mu    sync.Mutex
	names map[string]*turn
}

// turn is one name's: free holds a token while nobody has it, and held counts
// those who have it or wait for it — the name is let go of once none do.
type turn struct {
	free chan struct{}
	held int
}

// Take waits for a name's turn, until it is free or ctx ends; the func it
// answers gives the turn back.
func (each *InTurn) Take(ctx context.Context, name string) (func(), error) {
	each.mu.Lock()
	if each.names == nil {
		each.names = map[string]*turn{}
	}
	one := each.names[name]
	if one == nil {
		one = &turn{free: make(chan struct{}, 1)}
		one.free <- struct{}{}
		each.names[name] = one
	}
	one.held++
	each.mu.Unlock()
	leave := func() {
		each.mu.Lock()
		defer each.mu.Unlock()
		if one.held--; one.held == 0 {
			delete(each.names, name)
		}
	}
	select {
	case <-one.free:
		return func() {
			one.free <- struct{}{}
			leave()
		}, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
