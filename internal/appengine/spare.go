package appengine

import (
	"context"
	"slices"
	"sync"
)

// On a small server the engine has two children for calls, and one app's two
// slow calls hold them both: the next app's waited for one to end, a second
// or, at worst, as long as a call may run. So a call whose owner has none
// under way may take a spare child while one other owner's calls hold every
// place. The spare takes the module in behind the call, which goes on
// waiting for a place meanwhile and takes what is there first: it never waits
// longer for the spare. The owner who holds the places gives up nothing —
// with no one else there, its two calls run at once as before —, and on a
// server with more places a spare starts only where one owner holds all of
// them: its people's calls, and those no one waits for beside them.

// SparePlanned is the memory planned for from which a server has the memory
// for a spare child beside the others (Children).
const SparePlanned = 3 << 29

// owners tells whose calls hold the engine's places (Engine.places) and its
// spare children.
type owners struct {
	mu sync.Mutex
	// held counts the calls that hold a place, by owner, and spared those on a spare child.
	held, spared map[string]int
	spares       chan struct{}
	// otherwise closes as a call takes or leaves one, or a spare has its
	// module: whoever waits looks again whether there is a spare for it.
	otherwise chan struct{}
}

// size sets how many spares there are; calls under way keep theirs.
func (owners *owners) size(most int) {
	owners.mu.Lock()
	defer owners.mu.Unlock()
	if owners.held == nil {
		owners.held, owners.spared, owners.otherwise = map[string]int{}, map[string]int{}, make(chan struct{})
	}
	if cap(owners.spares) != most {
		owners.spares = make(chan struct{}, most)
	}
}

// besides are the spares owner may take one of now — nil unless one other
// owner's calls hold all of places — and what closes when that may change.
func (owners *owners) besides(owner string, places int) (chan struct{}, <-chan struct{}) {
	owners.mu.Lock()
	defer owners.mu.Unlock()
	if cap(owners.spares) == 0 {
		return nil, nil
	}
	if len(owners.held) == 1 && owners.held[owner] == 0 && owners.spared[owner] == 0 {
		for _, calls := range owners.held {
			if calls >= places {
				return owners.spares, owners.otherwise
			}
		}
	}
	return nil, owners.otherwise
}

// takes counts a call of owner's in counted until it is left.
func (owners *owners) takes(counted map[string]int, owner string) (left func()) {
	owners.mu.Lock()
	defer owners.mu.Unlock()
	counted[owner]++
	owners.changed()
	return func() {
		owners.mu.Lock()
		defer owners.mu.Unlock()
		if counted[owner]--; counted[owner] == 0 {
			delete(counted, owner)
		}
		owners.changed()
	}
}

// changed has whoever waits look again; the caller holds mu.
func (owners *owners) changed() {
	close(owners.otherwise)
	owners.otherwise = make(chan struct{})
}

// takePlace takes the call its place, a spare child's where it may have one,
// and answers how to give it back.
func (engine *Engine) takePlace(ctx context.Context, call Call) (leave func(), err error) {
	places, others := engine.placesFor(call)
	ordinary := *engine.places.Load()
	key, warmed := moduleKey(callFrame(call)), false
	besides := func() (chan struct{}, <-chan struct{}) {
		spares, otherwise := engine.owners.besides(call.Owner, cap(ordinary))
		if spares == nil || warmed || engine.rests(key) {
			return spares, otherwise
		}
		// Whoever holds the spare says so as they leave it.
		warmed = engine.warm(call, key, spares)
		return nil, otherwise
	}
	if call.Called || call.Unhurried || call.Owner == "" {
		besides = nil
	}
	taken, err := engine.takeOne(ctx, places, others, engine.config.Wait, besides)
	if err != nil {
		return nil, err
	}
	left := func() {}
	switch taken {
	case ordinary:
		left = engine.owners.takes(engine.owners.held, call.Owner)
	case places, others:
		// A place of the calls that only read, or of those another call waits for: no spare goes by those.
	default:
		left = engine.owners.takes(engine.owners.spared, call.Owner)
	}
	return func() {
		left()
		<-taken
	}, nil
}

// rests says a child that has the module rests.
func (engine *Engine) rests(key string) bool {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	return slices.ContainsFunc(engine.resting, func(each restingChild) bool { return each.child.loaded[key] })
}

// warm has the spare child take the call's module in, running nothing, and
// says whether it began to: not while another call has the spare.
func (engine *Engine) warm(call Call, key string, spares chan struct{}) bool {
	select {
	case spares <- struct{}{}:
	default:
		return false
	}
	call.load, call.Long = true, false
	go func() {
		defer func() {
			<-spares
			engine.owners.mu.Lock()
			defer engine.owners.mu.Unlock()
			engine.owners.changed()
		}()
		child, err := engine.take(key)
		if err != nil {
			return
		}
		up := engine.compiles()
		defer up()
		// Another child may be compiling it: its code is read then.
		made, others := makes(call)
		if others != nil {
			<-others
		}
		// A module that doesn't load is told to the call itself, as it runs.
		_, err = child.Run(context.Background(), call)
		if made != nil {
			made(err == nil)
		}
		engine.rest(child)
	}()
	return true
}
