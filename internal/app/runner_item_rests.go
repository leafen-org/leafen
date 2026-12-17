package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A background runner that takes its items in turn, the first waiting first,
// goes past one whose work fails: the item rests, twice as long after each
// failure, and then goes behind those that haven't failed. Taken first again
// at every turn, one that failed each time — a page's defect, a record that
// doesn't read — kept every other one waiting for as long as the server ran.
// The runner still waits a little after a failed turn, longer while nothing
// but failures comes, so a failure that is every item's isn't met by them all
// at once.
//
// The rests are kept in the server's memory alone, with nothing stored of
// them: what failed stays waiting as it was, and a server started again tries
// it at once. The store busy or unavailable is no item's failure, and the
// turn itself waits for it.

// itemRestMost is the longest an item rests between two tries.
const itemRestMost = time.Hour

type itemRest struct {
	failures int
	until    time.Time
}

type itemRests struct {
	first time.Duration
	mu    sync.Mutex
	items map[string]itemRest
}

// runnerItemRests are the rests of a runner's items, the first of them first
// long.
func runnerItemRests(app core.App, runner string, first time.Duration) *itemRests {
	return app.Store().GetOrSet("leafenItemRests:"+runner, func() any {
		return &itemRests{first: first, items: map[string]itemRest{}}
	}).(*itemRests)
}

// itemRestKey names an item known by several IDs, as itemRestKeySQL does.
func itemRestKey(ids ...string) string { return strings.Join(ids, " ") }

func itemRestKeySQL(columns ...string) string { return strings.Join(columns, " || ' ' || ") }

// failed has the item rest for its failure; false for one that is the
// store's, which rests no item.
func (rests *itemRests) failed(id string, err error, now time.Time) bool {
	if storePassing(err) {
		return false
	}
	rests.mu.Lock()
	defer rests.mu.Unlock()
	for other, rest := range rests.items {
		// Gone meanwhile, or its work done elsewhere.
		if now.Sub(rest.until) > itemRestMost {
			delete(rests.items, other)
		}
	}
	rest := rests.items[id]
	rest.until = now.Add(restAfterDefect(err, min(rests.first<<min(rest.failures, 20), itemRestMost)))
	rest.failures++
	rests.items[id] = rest
	return true
}

// hold has the item wait until then without a failure of its own.
func (rests *itemRests) hold(id string, until time.Time) {
	rests.mu.Lock()
	defer rests.mu.Unlock()
	rest := rests.items[id]
	rest.until = until
	rests.items[id] = rest
}

// done forgets the failures of an item whose work went through.
func (rests *itemRests) done(id string) {
	rests.mu.Lock()
	defer rests.mu.Unlock()
	delete(rests.items, id)
}

// pick has query, a runner's read of its next item, find one that hasn't
// failed, or else, of those whose rest is over, the one it has been over for
// longest: query is given a condition on key, an item's key in it, whose value
// is put among params. One that failed and is no longer waiting is forgotten.
func (rests *itemRests) pick(key string, params dbx.Params, now time.Time, query func(among string) error) error {
	rests.mu.Lock()
	failed, rested := make([]string, 0, len(rests.items)), []string{}
	for id, rest := range rests.items {
		failed = append(failed, id)
		if !now.Before(rest.until) {
			rested = append(rested, id)
		}
	}
	slices.SortFunc(rested, func(a, b string) int { return rests.items[a].until.Compare(rests.items[b].until) })
	rests.mu.Unlock()
	err := query(itemsLeftOut(key, params, failed))
	for _, id := range rested {
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		params["rested"] = id
		if err = query(" AND (" + key + ") = {:rested}"); errors.Is(err, sql.ErrNoRows) {
			rests.done(id)
		}
	}
	return err
}

func itemsLeftOut(key string, params dbx.Params, ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	encoded, _ := json.Marshal(ids) // strings always encode
	params["resting"] = string(encoded)
	return " AND (" + key + ") NOT IN (SELECT [[value]] FROM json_each({:resting}))"
}

// resting are the items resting now whose key starts with prefix, and when
// the first of them may be tried again.
func (rests *itemRests) resting(prefix string, now time.Time) ([]string, time.Time) {
	rests.mu.Lock()
	defer rests.mu.Unlock()
	ids, first := []string{}, time.Time{}
	for id, rest := range rests.items {
		if !now.Before(rest.until) || !strings.HasPrefix(id, prefix) {
			continue
		}
		ids = append(ids, id)
		if first.IsZero() || rest.until.Before(first) {
			first = rest.until
		}
	}
	return ids, first
}

// leavesOut is the condition that leaves the resting items out of a query
// that takes several items, each of which ends alone; "" while none rests.
func (rests *itemRests) leavesOut(key string, params dbx.Params, now time.Time) string {
	resting, _ := rests.resting("", now)
	return itemsLeftOut(key, params, resting)
}

// wait is how long a runner with nothing else to do waits: wait, its own (-1
// for until it is woken), or till the first resting item may be tried again.
func (rests *itemRests) wait(wait time.Duration, now time.Time) time.Duration {
	_, first := rests.resting("", now)
	if first.IsZero() {
		return wait
	}
	if left := max(first.Sub(now), time.Millisecond); wait < 0 || left < wait {
		return left
	}
	return wait
}
