package coderun

import (
	"context"
	"slices"
	"sync"
	"time"
)

// turns gives the one place there is to the runs that wait for it: those of
// people with an account before those of someone without, and among them the
// app's whose last turn was the longest ago, so apps take turns however many
// runs one of them has waiting.
type turns struct {
	mu    sync.Mutex
	taken bool
	waits []*waiting
	// served is when each app last had a turn, by a count of the turns.
	served map[string]int
	count  int
}

type waiting struct {
	owner string
	guest bool
	// given closes as its turn comes.
	given chan struct{}
}

// take waits for a turn while ctx lasts, for so long at most (ErrBusy), and
// answers how to give it back.
func (turns *turns) take(ctx context.Context, owner string, guest bool, most time.Duration) (leave func(), err error) {
	turns.mu.Lock()
	if !turns.taken {
		turns.gives(owner)
		turns.mu.Unlock()
		return turns.leave, nil
	}
	mine := &waiting{owner: owner, guest: guest, given: make(chan struct{})}
	turns.waits = append(turns.waits, mine)
	turns.mu.Unlock()
	late := time.NewTimer(most)
	defer late.Stop()
	select {
	case <-mine.given:
		return turns.leave, nil
	case <-ctx.Done():
		err = ctx.Err()
	case <-late.C:
		err = ErrBusy
	}
	turns.mu.Lock()
	defer turns.mu.Unlock()
	at := slices.Index(turns.waits, mine)
	if at < 0 {
		// It came at that very moment.
		return turns.leave, nil
	}
	turns.waits = slices.Delete(turns.waits, at, at+1)
	return nil, err
}

// gives counts a turn an app has now; the caller holds mu.
func (turns *turns) gives(owner string) {
	if turns.served == nil || len(turns.served) > 1000 {
		turns.served = map[string]int{}
	}
	turns.count++
	turns.taken, turns.served[owner] = true, turns.count
}

// leave gives the place to who is next.
func (turns *turns) leave() {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	if len(turns.waits) == 0 {
		turns.taken = false
		return
	}
	at := 0
	for index, each := range turns.waits {
		first := turns.waits[at]
		if each.guest != first.guest {
			if first.guest {
				at = index
			}
			continue
		}
		if turns.served[each.owner] < turns.served[first.owner] {
			at = index
		}
	}
	next := turns.waits[at]
	turns.waits = slices.Delete(turns.waits, at, at+1)
	turns.gives(next.owner)
	close(next.given)
}
