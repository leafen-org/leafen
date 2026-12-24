package platform

import (
	"context"
	"errors"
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
	// under is how many there are, and changing how many of them may change something.
	under, changing int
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
			runs.count(1, reads)
			runs.mu.Unlock()
			return func() {
				runs.mu.Lock()
				defer runs.mu.Unlock()
				runs.count(-1, reads)
			}, nil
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

func (runs *peoplesRuns) count(more int, reads bool) {
	runs.under += more
	if !reads {
		runs.changing += more
	}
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
	for over := time.Now().Add(behindWait); rests; {
		runs.mu.Lock()
		rests = runs.changing > 0
		runs.mu.Unlock()
		if rests && !time.Now().Before(over) {
			return open, errInUse
		}
		if rests {
			time.Sleep(idleLook)
		}
	}
	return open, nil
}
