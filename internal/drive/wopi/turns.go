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

// How many saves done are known of at once, the server's of the last minute
// (knownFor): past it the one done longest ago goes first, and letting go
// that names it waits for it as for one that hasn't come. A save not done,
// and one waited for, are known of as long as their requests are here,
// however many there are: none is turned away for another's. And the longest
// name of one.
const (
	mostDone    = 16384
	longestName = 64
)

type saveOnItsWay struct {
	came, done chan struct{}
	// asking is how many requests know it: the save's own, and those letting go after it.
	asking int
	ended  bool
}

// savesOnTheirWay are the named saves of the files, by file and name.
type savesOnTheirWay struct {
	mu    sync.Mutex
	known map[string]*saveOnItsWay
	// ended are those done, the one done longest ago first.
	ended []endedSave
}

type endedSave struct {
	key string
	at  time.Time
}

// named is the save of the file by that name, known from now on until its
// request says it is through with it (leave); nil for a name too long.
func (ways *savesOnTheirWay) named(fileID, name string) (one *saveOnItsWay, leave func()) {
	if name == "" || len(name) > longestName {
		return nil, func() {}
	}
	key := fileID + "\x00" + name
	ways.mu.Lock()
	defer ways.mu.Unlock()
	ways.forget(time.Now())
	if one = ways.known[key]; one == nil {
		one = &saveOnItsWay{came: make(chan struct{}), done: make(chan struct{})}
		if ways.known == nil {
			ways.known = map[string]*saveOnItsWay{}
		}
		ways.known[key] = one
	}
	one.asking++
	return one, func() {
		ways.mu.Lock()
		defer ways.mu.Unlock()
		// Waited for, and never come.
		if one.asking--; one.asking == 0 && !one.ended {
			delete(ways.known, key)
		}
	}
}

// forget lets go of the saves done long enough ago, and of the oldest past
// how many are known of.
func (ways *savesOnTheirWay) forget(now time.Time) {
	gone := max(0, len(ways.ended)-mostDone)
	for gone < len(ways.ended) && now.Sub(ways.ended[gone].at) > knownFor {
		gone++
	}
	for _, one := range ways.ended[:gone] {
		delete(ways.known, one.key)
	}
	ways.ended = ways.ended[gone:]
}

// begin is a named save come in, once the drive knows its token for the
// file's: answers what to call once it is done.
func (ways *savesOnTheirWay) begin(fileID, name string) func() {
	one, leave := ways.named(fileID, name)
	if one == nil {
		return leave
	}
	ways.mu.Lock()
	select {
	case <-one.came:
	default:
		close(one.came)
	}
	ways.mu.Unlock()
	return func() {
		ways.mu.Lock()
		if !one.ended {
			one.ended = true
			close(one.done)
			ways.ended = append(ways.ended, endedSave{fileID + "\x00" + name, time.Now()})
		}
		ways.mu.Unlock()
		leave()
	}
}

// wait answers once the save named is done, or plainly isn't coming,
// calling keep now and then while the save goes on.
func (ways *savesOnTheirWay) wait(ctx context.Context, fileID, name string, keep func()) {
	one, leave := ways.named(fileID, name)
	defer leave()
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
