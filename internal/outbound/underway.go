package outbound

import (
	"context"
	"errors"
	"slices"
	"sync"
)

// What apps have open past Leafen now — their sockets, and their calls on the
// way — so that a switch turned off ends them at once (Cut), rather than
// letting what was open go on as it was.

// Underway is one of them: whose it is, as its caller names the app (Call,
// Sockets), and the host it goes to.
type Underway struct{ Owner, Host string }

// held is one under way, and how it ends.
type held struct {
	Underway
	end func()
	cut bool
}

var underway struct {
	sync.Mutex
	all []*held
}

// hold counts one as under way until release: end stops it, from another
// goroutine. What may be let in no more is asked after it is held, so a switch
// turned off meanwhile either is seen or ends it.
func hold(what Underway, end func()) *held {
	one := &held{Underway: what, end: end}
	underway.Lock()
	defer underway.Unlock()
	underway.all = append(underway.all, one)
	return one
}

// becomes says how it ends from now on, a dial that is a connection now;
// false where it was cut already.
func (one *held) becomes(end func()) bool {
	underway.Lock()
	defer underway.Unlock()
	one.end = end
	return !one.cut
}

func (one *held) release() {
	underway.Lock()
	defer underway.Unlock()
	if at := slices.Index(underway.all, one); at >= 0 {
		underway.all = slices.Delete(underway.all, at, at+1)
	}
}

// errTurnedOff is why a call on its way ended with a switch.
var errTurnedOff = errors.New("apps' connections were turned off as it went")

// held counts a call to a host among those under way, until release.
func (call Call) held(ctx context.Context, host string) (on context.Context, release func()) {
	on, end := context.WithCancelCause(ctx)
	one := hold(Underway{Owner: call.Owner, Host: host}, func() { end(errTurnedOff) })
	return on, func() {
		one.release()
		end(nil)
	}
}

// ended is why a call failed: that apps' calls go out no more, where that is
// what ended it, rather than how it broke off.
func (call Call) ended(err error) error {
	if err != nil && call.Closed != nil {
		if closed := call.Closed(); closed != nil {
			return closed
		}
	}
	return err
}

// Cut ends those under way that a switch lets go on no longer, and says how
// many they were.
func Cut(over func(Underway) bool) int {
	underway.Lock()
	open := slices.Clone(underway.all)
	underway.Unlock()
	ends := 0
	for _, one := range open {
		// Asked with nothing held: what is asked may look a name up.
		if !over(one.Underway) {
			continue
		}
		underway.Lock()
		one.cut = true
		end := one.end
		underway.Unlock()
		end()
		ends++
	}
	return ends
}
