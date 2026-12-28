package datafiles

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// Opening is a service's file open once: from when the server opens it as it
// starts (File.Open) to when it closes it as it stops (File.Close). A server
// starts again in the same program where the desktop app's own finishes a
// restore or a takeover, and the file then opens anew, often with other data.
// What a service makes of its file and runs beside its requests is the
// opening's: made again for the next, and over with this one, so nothing
// answers from a file that closed or from what was read of data since
// replaced, and no loop runs twice (2026-12-16: the drive answered every
// request from the file the first start had opened until the app was quit,
// and each start left the messenger one more set of its loops).
//
// It ends in two steps. As the server's stop begins, its work begins nothing
// more and finishes what it is at (Stop, Stopping); as the file closes, what
// still runs is cut off (End): the opening is a context, done then, for what
// the work asks of the file and of others.
//
// An opening made as a service is turned on while the server serves (Wake)
// begins in two steps as well: its work waits (Begun) until the service is
// open to people, as one a start makes for a service that is yet to hear what
// it missed does (BeginLater). One turned on in vain — its file open, its
// handlers made, and then the choice not saved — has so sent nothing, deleted
// nothing and left nothing running.
type Opening struct {
	context.Context
	// begun is closed once the opening's work may begin.
	begun    <-chan struct{}
	cut      context.CancelFunc
	stopping chan struct{}
	stopped  sync.Once
	made     sync.Once

	mu sync.Mutex
	// running counts the opening's work by its name; quiet, when someone
	// waits for it, is closed once none runs.
	running map[string]int
	quiet   chan struct{}
}

// Once makes what the service answers with from the file, the first time it
// is called for the opening.
func (opening *Opening) Once(make func()) { opening.made.Do(make) }

// Stop has the opening's work begin nothing more: the service's part of the
// server's stop calls it (its Shutdown).
func (opening *Opening) Stop() { opening.stopped.Do(func() { close(opening.stopping) }) }

// Begun is closed once the opening's work may begin: at once, but for one
// whose work begins later (beginsBy). At once too for a nil opening.
func (opening *Opening) Begun() <-chan struct{} {
	if opening == nil {
		return already
	}
	return opening.begun
}

// Stopping is closed once the opening's work is to begin nothing more; a
// loop waits on it beside what it waits for, and returns. Never, for a nil
// opening.
func (opening *Opening) Stopping() <-chan struct{} {
	if opening == nil {
		return nil
	}
	return opening.stopping
}

// Over says whether the opening's work is to begin nothing more.
func (opening *Opening) Over() bool {
	select {
	case <-opening.Stopping():
		return true
	default:
		return false
	}
}

// Go runs work of the opening's beside the requests, by a name an
// administrator may read in the server's log: End waits for it. It starts
// once the opening's work may (Begun), and not once the opening is over. The
// service guards it against its panics.
func (opening *Opening) Go(name string, work func()) {
	opening.mu.Lock()
	defer opening.mu.Unlock()
	if opening.Over() {
		return
	}
	opening.running[name]++
	go func() {
		defer func() {
			opening.mu.Lock()
			defer opening.mu.Unlock()
			if opening.running[name]--; opening.running[name] == 0 {
				delete(opening.running, name)
			}
			if len(opening.running) == 0 && opening.quiet != nil {
				close(opening.quiet)
				opening.quiet = nil
			}
		}()
		select {
		case <-opening.Begun():
		case <-opening.Stopping():
			return
		}
		work()
	}()
}

// settled waits for the opening's work to end, for a while at most.
func (opening *Opening) settled(wait time.Duration) bool {
	opening.mu.Lock()
	if len(opening.running) == 0 {
		opening.mu.Unlock()
		return true
	}
	if opening.quiet == nil {
		opening.quiet = make(chan struct{})
	}
	quiet := opening.quiet
	opening.mu.Unlock()
	over := time.NewTimer(wait)
	defer over.Stop()
	select {
	case <-quiet:
		return true
	case <-over.C:
		return false
	}
}

// Openings holds a service's opening while its file is open.
type Openings struct {
	mu  sync.Mutex
	now *Opening
}

// already is a channel closed from the start.
var already = func() chan struct{} {
	closed := make(chan struct{})
	close(closed)
	return closed
}()

func newOpening(begun <-chan struct{}) *Opening {
	ctx, cut := context.WithCancel(context.Background())
	return &Opening{Context: ctx, begun: begun, cut: cut, stopping: make(chan struct{}), running: map[string]int{}}
}

// unopened is the opening of a file that isn't open: over, and cut off.
var unopened = func() *Opening {
	opening := newOpening(already)
	opening.Stop()
	opening.cut()
	return opening
}()

// Begin begins an opening, once the service's file has opened, with the ctx
// the server opened it by (File.Open), which says whether its work waits
// (beginsBy). One begun before that didn't end — the file opened again without
// closing — is cut off.
func (openings *Openings) Begin(ctx context.Context) *Opening {
	opening := newOpening(beginsBy(ctx))
	openings.mu.Lock()
	before := openings.now
	openings.now = opening
	openings.mu.Unlock()
	if before != nil {
		before.Stop()
		before.cut()
	}
	return opening
}

// Now is the opening there is; while the service's file isn't open, one that
// is over.
func (openings *Openings) Now() *Opening {
	openings.mu.Lock()
	defer openings.mu.Unlock()
	if openings.now == nil {
		return unopened
	}
	return openings.now
}

// End ends the opening there is, just before the service closes its file
// (File.Close, whose ctx it takes): its work finishes what it is at for half
// the time there is, is cut off then and has a quarter more to return. The
// rest is the file's, which closes all the same: the error names what still
// ran, for the server's log.
func (openings *Openings) End(ctx context.Context) error {
	openings.mu.Lock()
	opening := openings.now
	openings.now = nil
	openings.mu.Unlock()
	if opening == nil {
		return nil
	}
	opening.Stop()
	left := 2 * time.Second
	if until, ends := ctx.Deadline(); ends {
		left = max(time.Until(until), 0)
	}
	finished := opening.settled(left / 2)
	opening.cut()
	if finished || opening.settled(left/4) {
		return nil
	}
	opening.mu.Lock()
	defer opening.mu.Unlock()
	names := slices.Sorted(maps.Keys(opening.running))
	if len(names) == 0 {
		return nil
	}
	return fmt.Errorf("still at work as the file closed: %s", strings.Join(names, ", "))
}
