package outbound

import (
	"net/http"
	"sync"
	"time"
)

// Gate lets an app's endpoint requests in within its limits, as page
// plugins' and apps' endpoints both do: requests a minute for each caller
// (a person, or for a public endpoint where a request comes from — an
// address, or the browser behind one that hides who is behind it), all of
// one place's callers together where they have one (AdmitPlaced), and at
// once for the app, of which one caller holds at most half, so slow
// requests of one can't shut the others out. A request turned away for now holds a ticket, and
// waiting requests go in the order they came: the first that may go goes
// (2026-10-18: requests that looked again every 50 ms were overtaken by new
// ones until their wait ran out). One that would wait longer than its sender
// does is turned away at once instead, and each turned away is told when to
// come again (gate_later.go).
type Gate struct {
	mu      sync.Mutex
	windows map[string]*window
	running map[string]int
	// waiting are the requests of each app waiting for their turn, in the
	// order they came.
	waiting map[string][]gateWaiter
	tickets uint64
	// held are the apps whose requests all wait for now (Hold).
	held map[string]bool
	// paces are how fast each app answers (gate_later.go).
	paces map[string]*gatePace
}

// GateLimits are an app's endpoint limits: requests a minute for each caller, and at once for the app.
type GateLimits struct {
	PerMinute  int
	Concurrent int
	// PlacePerMinute is the requests a minute all of one place's callers
	// make together, for callers counted with their place (AdmitPlaced).
	PlacePerMinute int
	// Wait is how long a request waits for its turn; without it, one is never
	// turned away for the length of the line.
	Wait time.Duration
}

type gateWaiter struct {
	ticket uint64
	caller string
}

// NewGate makes an empty gate.
func NewGate() *Gate {
	return &Gate{windows: map[string]*window{}, running: map[string]int{}, waiting: map[string][]gateWaiter{}, held: map[string]bool{},
		paces: map[string]*gatePace{}}
}

// GateHoldWait is how long a hold waits for the requests under way: well
// inside what those it holds back wait.
const GateHoldWait = 5 * time.Second

// Hold has an app's requests wait in line until resume, as they wait while
// the app is busy, or until the app stops, and waits a moment for those under
// way to end; quiet is whether they all did.
func (gate *Gate) Hold(app string) (resume func(), quiet bool) {
	gate.mu.Lock()
	gate.held[app] = true
	gate.mu.Unlock()
	resume = func() { gate.Resume(app) }
	for deadline := time.Now().Add(GateHoldWait); ; time.Sleep(20 * time.Millisecond) {
		gate.mu.Lock()
		under := gate.running[app]
		gate.mu.Unlock()
		if under == 0 || !time.Now().Before(deadline) {
			return resume, under == 0
		}
	}
}

// Resume lets an app's held requests go on.
func (gate *Gate) Resume(app string) {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	delete(gate.held, app)
}

// Admit counts a request against the caller's minute and the app's requests
// under way: 0 when it may go on, with release to call after, or the status
// refusing it — 429 past the minute, 503 while it waits its turn (asking
// again with the same ticket keeps its place; Leave gives it up), or, with no
// ticket, where the line is too long for it to have one (GateLimits.Wait).
func (gate *Gate) Admit(app, caller string, limits GateLimits, now time.Time, ticket *uint64) (func(), int) {
	return gate.AdmitPlaced(app, caller, "", limits, now, ticket)
}

// AdmitPlaced is Admit for a caller counted with its place too: where place
// isn't "", all of that place's callers' requests to the app count together
// against limits.PlacePerMinute as well — behind an address that hides who
// is behind it each browser there is a caller of its own, and a visitor who
// writes a new one for each request must buy no more than the place's
// count. A request is counted against both or neither.
func (gate *Gate) AdmitPlaced(app, caller, place string, limits GateLimits, now time.Time, ticket *uint64) (func(), int) {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	key := app + "\x00" + caller
	current, together := gate.windowLocked(key, now), (*window)(nil)
	if place != "" {
		// Two zero bytes: no caller's name begins with one.
		together = gate.windowLocked(app+"\x00\x00"+place, now)
	}
	if current.count >= limits.PerMinute || together != nil && together.count >= limits.PlacePerMinute {
		gate.leaveLocked(app, ticket)
		return nil, http.StatusTooManyRequests
	}
	free := func(caller string) bool {
		return !gate.held[app] && gate.running[app] < limits.Concurrent && gate.running[app+"\x00"+caller] < max(1, limits.Concurrent/2)
	}
	ahead := false
	for _, waiter := range gate.waiting[app] {
		if waiter.ticket == *ticket {
			break
		}
		if free(waiter.caller) {
			ahead = true
			break
		}
	}
	if ahead || !free(caller) {
		if *ticket == 0 {
			if !gate.held[app] && gate.tooLongLocked(app, caller, limits) {
				return nil, http.StatusServiceUnavailable
			}
			gate.tickets++
			*ticket = gate.tickets
			gate.waiting[app] = append(gate.waiting[app], gateWaiter{ticket: *ticket, caller: caller})
		}
		return nil, http.StatusServiceUnavailable
	}
	gate.leaveLocked(app, ticket)
	current.count++
	if together != nil {
		together.count++
	}
	gate.running[app]++
	gate.running[key]++
	if len(gate.windows) > 10000 {
		for name, stale := range gate.windows {
			if now.Sub(stale.started) >= time.Minute {
				delete(gate.windows, name)
			}
		}
	}
	// By the wall's clock, which the gate's now may be ahead of.
	began := time.Now()
	return func() {
		gate.mu.Lock()
		gate.tookLocked(app, time.Since(began), limits.Concurrent)
		for _, held := range []string{app, key} {
			gate.running[held]--
			if gate.running[held] <= 0 {
				delete(gate.running, held)
			}
		}
		gate.mu.Unlock()
	}, 0
}

// windowLocked is key's minute at now, a new one once the last is over.
func (gate *Gate) windowLocked(key string, now time.Time) *window {
	current := gate.windows[key]
	if current == nil || now.Sub(current.started) >= time.Minute {
		current = &window{started: now}
		gate.windows[key] = current
	}
	return current
}

// Leave gives up a request's place among those waiting, if it has one.
func (gate *Gate) Leave(app string, ticket *uint64) {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.leaveLocked(app, ticket)
}

func (gate *Gate) leaveLocked(app string, ticket *uint64) {
	if *ticket == 0 {
		return
	}
	waiting := gate.waiting[app]
	for index, waiter := range waiting {
		if waiter.ticket == *ticket {
			waiting = append(waiting[:index], waiting[index+1:]...)
			break
		}
	}
	if len(waiting) == 0 {
		delete(gate.waiting, app)
	} else {
		gate.waiting[app] = waiting
	}
	*ticket = 0
}
