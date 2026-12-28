package delivery

import (
	"sync"
	"time"
)

// A desktop app's ask for what came for its person (desktop.go) may wait at
// the server till there is something to say, rather than be asked every few
// seconds: whatever changes what waits for a person — a push queued for them,
// one of their notices read in the messenger, the documents or an app —
// says so here (DesktopChanged), at one place for every service, and the ask
// that waits (DesktopWait) looks again. Never what changed: the ask reads that
// as it always does.

// desktopChangeKept is how long a change is remembered: a push falls due a
// moment after it is queued, and an ask made meanwhile looks again then
// (DesktopWait.ChangedAt).
const desktopChangeKept = time.Minute

// desktopWaits are the asks waiting, by their person, and when what waits for
// a person last changed.
type desktopWaits struct {
	mu      sync.Mutex
	waiting map[string]map[*DesktopWait]struct{}
	changed map[string]time.Time
}

// DesktopWait is an ask waiting.
type DesktopWait struct {
	waits  *desktopWaits
	userID string
	// Changed says something may have changed for the person, Over that one of
	// their sign-ins ended: the ask answers as it stands, and the next hears
	// whether it was its own.
	Changed, Over chan struct{}
}

// DesktopWait has an ask of a person's desktop app hear of changes from now
// on, till it leaves (Leave).
func (server *Server) DesktopWait(userID string) *DesktopWait {
	waits := &server.desktopWaits
	wait := &DesktopWait{waits: waits, userID: userID, Changed: make(chan struct{}, 1), Over: make(chan struct{}, 1)}
	waits.mu.Lock()
	defer waits.mu.Unlock()
	if waits.waiting == nil {
		waits.waiting = map[string]map[*DesktopWait]struct{}{}
	}
	if waits.waiting[userID] == nil {
		waits.waiting[userID] = map[*DesktopWait]struct{}{}
	}
	waits.waiting[userID][wait] = struct{}{}
	return wait
}

// Leave ends it.
func (wait *DesktopWait) Leave() {
	wait.waits.mu.Lock()
	defer wait.waits.mu.Unlock()
	delete(wait.waits.waiting[wait.userID], wait)
	if len(wait.waits.waiting[wait.userID]) == 0 {
		delete(wait.waits.waiting, wait.userID)
	}
}

// ChangedAt is when what waits for the person last changed, within the last
// minute; the zero time for none known.
func (wait *DesktopWait) ChangedAt() time.Time {
	wait.waits.mu.Lock()
	defer wait.waits.mu.Unlock()
	return wait.waits.changed[wait.userID]
}

// DesktopChanged says that what waits for people may have changed: something
// came for them, or they read something, on whatever device. It may be said
// within the change's transaction: an ask looks a moment later.
func (server *Server) DesktopChanged(userIDs ...string) {
	waits, now := &server.desktopWaits, time.Now()
	waits.mu.Lock()
	defer waits.mu.Unlock()
	for userID, at := range waits.changed {
		if now.Sub(at) > desktopChangeKept {
			delete(waits.changed, userID)
		}
	}
	if waits.changed == nil {
		waits.changed = map[string]time.Time{}
	}
	for _, userID := range userIDs {
		if userID == "" {
			continue
		}
		waits.changed[userID] = now
		for wait := range waits.waiting[userID] {
			tell(wait.Changed)
		}
	}
}

// DesktopWaitsOver ends the asks of people one of whose sign-ins ended.
func (server *Server) DesktopWaitsOver(userIDs ...string) {
	server.desktopWaits.mu.Lock()
	defer server.desktopWaits.mu.Unlock()
	for _, userID := range userIDs {
		for wait := range server.desktopWaits.waiting[userID] {
			tell(wait.Over)
		}
	}
}

// tell leaves word where none waits to be heard already.
func tell(word chan struct{}) {
	select {
	case word <- struct{}{}:
	default:
	}
}
