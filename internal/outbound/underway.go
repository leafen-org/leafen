package outbound

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"sync"
)

// What apps have open past Leafen now — their sockets, and their calls on the
// way — so that what is turned off ends them at once (Cut), rather than
// letting what was open go on as it was.

// Underway is one of them: whose it is, as its caller names the app (Call,
// Sockets), and the host it goes to.
type Underway struct {
	Owner, Host string
	// shut are its caller's words of why it may go on no more, each nil while it may.
	shut []func() error
}

// Shut is why its caller lets one go on no more (Call.Closed, Sockets.Stands),
// nil while it does.
func (open Underway) Shut() error {
	for _, why := range open.shut {
		if err := why(); err != nil {
			return err
		}
	}
	return nil
}

// Way is where a call goes: an address, and the approved entry it goes there
// by; no entry where it reads the web, and neither where it goes to a webhook,
// whose address is its own secret.
type Way struct {
	To    *url.URL
	Entry *Entry
}

// shut is why a call goes no more by a way, nil while it may.
func (call Call) shut(way Way) error {
	if call.Closed == nil {
		return nil
	}
	return call.Closed(way)
}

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

// wasCut says it was ended by what is closed, or given anew (Cut).
func (one *held) wasCut() bool {
	underway.Lock()
	defer underway.Unlock()
	return one.cut
}

// also has it go on only while one thing more lets it, and answers why it
// doesn't now, nil where it does.
func (one *held) also(why func() error) error {
	underway.Lock()
	one.shut = append(slices.Clone(one.shut), why)
	underway.Unlock()
	return why()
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

// going is a call among those under way, and the way it goes now.
type going struct {
	*held
	call Call
	done context.CancelCauseFunc
}

// held counts a call among those under way, until over.
func (call Call) held(ctx context.Context) (on context.Context, one *going) {
	on, done := context.WithCancelCause(ctx)
	return on, &going{held: hold(Underway{Owner: call.Owner}, func() { done(errTurnedOff) }), call: call, done: done}
}

// over ends its being under way.
func (one *going) over() {
	one.release()
	one.done(nil)
}

// goes says by which way the call goes from now on, one it is sent on to among
// them, and answers why it may not: asked once it counts as under way there,
// so what is closed meanwhile either is seen here or ends it (Cut).
func (one *going) goes(way Way, host string) error {
	why := func() error { return one.call.shut(way) }
	underway.Lock()
	one.Host, one.held.shut = host, []func() error{why}
	underway.Unlock()
	return why()
}

// ended is why a call failed: that apps' calls go out no more that way, where
// that is what ended it, rather than how it broke off.
func (call Call) ended(err error, way Way) error {
	if err != nil {
		if closed := call.shut(way); closed != nil {
			return closed
		}
	}
	return err
}

// Cut ends those under way that may go on no longer, and says how many they were.
func Cut(over func(Underway) bool) int {
	underway.Lock()
	open, now := slices.Clone(underway.all), make([]Underway, len(underway.all))
	for index, one := range open {
		now[index] = one.Underway
	}
	underway.Unlock()
	ends := 0
	for index, one := range open {
		// Asked with nothing held: what is asked may look a name up.
		if !over(now[index]) {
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
