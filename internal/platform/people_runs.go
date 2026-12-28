package platform

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"
)

// peoplesRuns counts the runs of an app that someone waits for, a guest too,
// from before each takes its place until it ends, and keeps those that would
// change something from beginning while another version is put in: between the
// version's steps of the app's data and its own code there is a moment when the
// data is the new version's and the code still the one before. A run that comes
// then waits the moment out, and is the new version's (perform). One that only
// reads goes on: the copy kept of a large file before its steps takes a while.
//
// What no one waits for is held back in its line (waitingLine.hold).
type peoplesRuns struct {
	mu sync.Mutex
	// under is how many there are, and changing what is closed as each ends of those that may change something.
	under    int
	changing map[chan struct{}]struct{}
	// shut is there while another version is put in, and closed as it is.
	shut chan struct{}
}

// enter counts a run from now until left, and has one that may change something
// wait while another version is put in, for wait at most (errAppBusy).
func (runs *peoplesRuns) enter(ctx context.Context, reads bool, wait time.Duration) (left func(), err error) {
	over := time.NewTimer(wait)
	defer over.Stop()
	for {
		runs.mu.Lock()
		shut := runs.shut
		if shut == nil || reads {
			defer runs.mu.Unlock()
			return runs.count(reads), nil
		}
		runs.mu.Unlock()
		select {
		case <-shut:
		case <-over.C:
			return nil, errAppBusy
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// shuts says another version is being put in now, and what is closed as it is:
// what the app keeps running begins as that one (version_runs.go).
func (runs *peoplesRuns) shuts() (<-chan struct{}, bool) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	return runs.shut, runs.shut != nil
}

// count counts a run until left; the caller holds mu.
func (runs *peoplesRuns) count(reads bool) (left func()) {
	ended := make(chan struct{})
	runs.under++
	if !reads {
		if runs.changing == nil {
			runs.changing = map[chan struct{}]struct{}{}
		}
		runs.changing[ended] = struct{}{}
	}
	return func() {
		runs.mu.Lock()
		defer runs.mu.Unlock()
		runs.under--
		delete(runs.changing, ended)
		close(ended)
	}
}

// rest waits, while ctx lasts, for those under way now that may change
// something to end, and says whether they did; those that begin meanwhile are
// not waited for.
func (runs *peoplesRuns) rest(ctx context.Context) bool {
	runs.mu.Lock()
	under := slices.Collect(maps.Keys(runs.changing))
	runs.mu.Unlock()
	for _, ended := range under {
		select {
		case <-ended:
		case <-ctx.Done():
			return false
		}
	}
	return true
}

// none says no one waits for a run of the app now.
func (runs *peoplesRuns) none() bool {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	return runs.under == 0
}

// errInUse is a version that would come by itself as someone uses the app.
var errInUse = errors.New("the app is in use")

// shutOut keeps people's runs that may change something of an app's from
// beginning, until open: another version of it is put in, one at a time. rests
// has those under way end first, for as long as what it runs behind has to
// (errInUse). An app put in anew has none.
func (app *installed) shutOut(rests bool) (open func(), err error) {
	if app == nil {
		return func() {}, nil
	}
	runs, shut := &app.places.people, make(chan struct{})
	runs.mu.Lock()
	runs.shut = shut
	runs.mu.Unlock()
	open = sync.OnceFunc(func() {
		runs.mu.Lock()
		defer runs.mu.Unlock()
		runs.shut = nil
		close(shut)
	})
	if rests {
		over, stop := context.WithTimeout(context.Background(), behindWait)
		defer stop()
		if !runs.rest(over) {
			return open, errInUse
		}
	}
	return open, nil
}
