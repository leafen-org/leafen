package app

import (
	"encoding/json"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A page's search entry and its reminders, mentions and links are made again
// from the whole page after each change, in the background. For a long page
// changed again and again — an import adding blocks to it a turn at a time —
// that is work in the page's size after every turn, and it took most of the
// server (2026-10-15: at 15,000 blocks, half of the import's time and its
// memory churn). So a page waits, before it is made again, ten times as long
// as it took to make last: a small page at once, a long one every few
// seconds while it keeps changing, and once more when it stops.
//
// A page's search entry also waits a few seconds after it was made, however
// quickly that went: a page being typed changes every second, and a page of
// 750 KB made again at each change was most of a busy server's work
// (2026-10-20). Its last words are found a few seconds later; reminders and
// mentions don't wait, as people expect them as they
// type.

const (
	projectionPaceFactor = 10
	// A page made faster than this isn't held back.
	projectionPaceFloor = 20 * time.Millisecond
	// Nor is any page held longer than this.
	projectionPaceCeiling = 30 * time.Second
	// How long a page's search entry waits after it was made.
	searchProjectionGap = 3 * time.Second
)

type projectionPace struct {
	mu    sync.Mutex
	gap   time.Duration
	next  map[string]time.Time
	swept time.Time
	// rests are how long each page a defect stopped waits (rest).
	rests map[string]time.Duration
}

func newProjectionPace(gap time.Duration) *projectionPace {
	return &projectionPace{gap: gap, next: map[string]time.Time{}, rests: map[string]time.Duration{}}
}

var (
	searchProjectionPace   = newProjectionPace(searchProjectionGap)
	reminderProjectionPace = newProjectionPace(0)
)

// ready reports whether a page may be made now, and else when it may.
func (pace *projectionPace) ready(pageID string, now time.Time) (bool, time.Time) {
	pace.mu.Lock()
	defer pace.mu.Unlock()
	next, held := pace.next[pageID]
	if !held || !now.Before(next) {
		return true, time.Time{}
	}
	return false, next
}

// made notes how long a page took to make, starting at began.
func (pace *projectionPace) made(pageID string, began, now time.Time) {
	took := now.Sub(began)
	wait := pace.gap
	if took >= projectionPaceFloor {
		wait = max(wait, min(took*projectionPaceFactor, projectionPaceCeiling))
	}
	pace.mu.Lock()
	defer pace.mu.Unlock()
	delete(pace.rests, pageID)
	if wait <= 0 {
		delete(pace.next, pageID)
		return
	}
	pace.next[pageID] = now.Add(wait)
	// Pages long done with leave the table, looked for once a second: with
	// a gap every page made is in it a while.
	if now.Sub(pace.swept) < time.Second {
		return
	}
	pace.swept = now
	for id, next := range pace.next {
		if now.Sub(next) > projectionPaceCeiling {
			delete(pace.next, id)
			delete(pace.rests, id)
		}
	}
}

// rest holds a page whose making met a defect (panic_guard.go) as long as a
// runner's loop rests after one — a minute, then twice as long each time it
// meets one again, an hour at most — so the others go on and its panic is
// logged now and then, not at every turn.
func (pace *projectionPace) rest(pageID string, now time.Time) {
	pace.mu.Lock()
	defer pace.mu.Unlock()
	rest := min(max(2*pace.rests[pageID], runnerDefectRest), runnerDefectRestMost)
	pace.rests[pageID], pace.next[pageID] = rest, now.Add(rest)
}

// withoutResting is the condition that leaves out of a query the pages a
// defect keeps waiting now, its value put among params; "" while none does.
// Read among the first of a runner's window, they would keep the others from
// ever being looked at.
func (pace *projectionPace) withoutResting(column string, params dbx.Params, now time.Time) string {
	pace.mu.Lock()
	defer pace.mu.Unlock()
	resting := []string{}
	for id := range pace.rests {
		if now.Before(pace.next[id]) {
			resting = append(resting, id)
		}
	}
	if len(resting) == 0 {
		return ""
	}
	encoded, _ := json.Marshal(resting) // strings always encode
	params["resting"] = string(encoded)
	return " AND " + column + " NOT IN (SELECT [[value]] FROM json_each({:resting}))"
}
