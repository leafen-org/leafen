package wopi

import (
	"context"
	"sync"
	"time"
)

// A save on its way as an editor's page is left goes on after the page is
// gone (the browser keeps a small request going), and so does the page's
// letting go of the lock the save is under. The two travel apart and may
// reach the drive in either order: the lock let go of first, the save was
// refused, and what was typed last was on that device alone till it opened
// the file again — no one else saw it meanwhile. So Leafen's editors name
// each save they send (X-Leafen-Save), letting go names the one still on its
// way (X-Leafen-After-Save), and the lock is let go of once that save is
// done, or once it plainly isn't coming: the page cut it before it went.
const (
	saveHeader      = "X-Leafen-Save"
	afterSaveHeader = "X-Leafen-After-Save"
)

var (
	// How long letting go waits for a save named that hasn't come, and for
	// one that came to be done: a large one goes on after its page as long
	// as a browser keeps the worker carrying it (web/public/sw-saves.js),
	// five minutes, on a slow line too.
	notComing  = 10 * time.Second
	longestDue = 5 * time.Minute
	// How often the lock is kept meanwhile, as its editor kept it: Leafen's
	// own lapses three minutes after it was last kept (internal/drive/v3),
	// and the save after it would be refused.
	keepEvery = time.Minute
	// How long a save is known of after it is done, for a letting go that
	// comes after it.
	knownFor = time.Minute
)

// The most saves known of at once, and the longest name: a request names
// one before the drive has checked whom it is from.
const (
	mostKnown   = 1024
	longestName = 64
)

type saveOnItsWay struct {
	came, done chan struct{}
	heard      time.Time
	finished   time.Time
}

// savesOnTheirWay are the named saves of the files, by file and name.
type savesOnTheirWay struct {
	mu    sync.Mutex
	known map[string]*saveOnItsWay
}

// named is the save of the file by that name, known from now on; nil for one
// that can't be: a name too long, or too many known.
func (ways *savesOnTheirWay) named(fileID, name string) *saveOnItsWay {
	if name == "" || len(name) > longestName {
		return nil
	}
	now := time.Now()
	ways.mu.Lock()
	defer ways.mu.Unlock()
	if ways.known == nil {
		ways.known = map[string]*saveOnItsWay{}
	}
	for key, one := range ways.known {
		if !one.finished.IsZero() && now.Sub(one.finished) > knownFor || one.finished.IsZero() && now.Sub(one.heard) > longestDue+knownFor {
			delete(ways.known, key)
		}
	}
	key := fileID + "\x00" + name
	one := ways.known[key]
	if one == nil {
		if len(ways.known) >= mostKnown {
			return nil
		}
		one = &saveOnItsWay{came: make(chan struct{}), done: make(chan struct{}), heard: now}
		ways.known[key] = one
	}
	return one
}

// begin is a named save come in: answers what to call once it is done.
func (ways *savesOnTheirWay) begin(fileID, name string) func() {
	one := ways.named(fileID, name)
	if one == nil {
		return func() {}
	}
	ways.mu.Lock()
	if one.finished.IsZero() {
		select {
		case <-one.came:
		default:
			close(one.came)
		}
	}
	ways.mu.Unlock()
	return func() {
		ways.mu.Lock()
		defer ways.mu.Unlock()
		if one.finished.IsZero() {
			one.finished = time.Now()
			close(one.done)
		}
	}
}

// wait answers once the save named is done, or plainly isn't coming,
// calling keep now and then while the save goes on.
func (ways *savesOnTheirWay) wait(ctx context.Context, fileID, name string, keep func()) {
	one := ways.named(fileID, name)
	if one == nil {
		return
	}
	coming := time.NewTimer(notComing)
	defer coming.Stop()
	select {
	case <-one.came:
	case <-one.done:
		return
	case <-coming.C:
		return
	case <-ctx.Done():
		return
	}
	due := time.NewTimer(longestDue)
	defer due.Stop()
	kept := time.NewTicker(keepEvery)
	defer kept.Stop()
	for {
		select {
		case <-one.done:
			return
		case <-due.C:
			return
		case <-ctx.Done():
			return
		case <-kept.C:
			keep()
		}
	}
}
