// Package clockback says when a server goes by a clock that was put back.
//
// A server whose clock ran ahead — hours, by a time zone taken for another, or
// days — and was put right goes by what it wrote down meanwhile: a time to come
// again that lies as far ahead as the clock had been, a run made of a time still
// to come. Whatever comes again at set times rested for as long, started again
// or not, and no one was told (2026-12-29).
//
// It isn't gone by at once. A device that keeps no time while it is off starts
// years or days behind and has its clock put right a moment later, by the
// network: taken for one that had been ahead, all it did lately would be done
// anew. The clock has to stay where it is for a while first, and to be past the
// day the program was made. What comes again waits meanwhile, as it did.
//
// The rule is here alone: the apps' and page plugins' schedules, databases'
// automations, backups, and a service's own (the messenger's reminders and
// workflows) go by it, each with what it has written down.
package clockback

import (
	"slices"
	"time"
)

const (
	// Slack is how far back a clock goes as it is kept right, a minute or two,
	// over which what comes again waits and nothing goes twice.
	Slack = 2 * time.Minute
	// Stays is how long a clock put back has to stay so.
	Stays = 5 * time.Minute
	// Late is how late something comes that was taken back to an earlier time and
	// passed over: longer than it can have waited for the clock to stay so.
	Late = 2 * Stays
)

// Ahead says whether a moment written down is one of a clock since put back.
func Ahead(at, now time.Time) bool { return at.Round(0).After(now.Round(0).Add(Slack)) }

// Passed says whether something due at a time, that came at that time or later
// before, isn't to come again: it does on time, by a clock that was put back,
// and not late, as one that was behind is put right.
func Passed(due, came, now time.Time) bool { return !came.Before(due) && now.Sub(due) > Late }

// PassedAny says so of something that came at any of some moments.
func PassedAny(due, now time.Time, came []time.Time) bool {
	return slices.ContainsFunc(came, func(at time.Time) bool { return Passed(due, at, now) })
}

// After is the moment what comes again is counted from as it is brought back:
// the first moment of the minute it goes on from is a time of its own too, but
// none it came at already, or that was over as it was made or set anew. A server
// is started, and looks, just before a time as well. Moments a clock that ran
// ahead wrote down say nothing.
func After(from, now time.Time, done ...time.Time) time.Time {
	after := from.Add(-time.Second)
	for _, at := range done {
		if at.After(after) && !Ahead(at, now) {
			after = at
		}
	}
	return after
}

// Back is a clock found put back that is waited for; its zero value is none.
type Back struct {
	// since is when it was found, as time passes, and from the first minute it said.
	since, from time.Time
}

// Found is told, each time it is looked at, that the clock stands before what
// was written down. It says whether that clock is gone by now, and from which
// minute on: what came due since then is due too. madeAt is a moment the
// program was made after, zero where that isn't known.
func (back *Back) Found(now, madeAt time.Time) (from time.Time, goes bool) {
	// One that went on by more than has passed was put on, or put right, meanwhile: it is waited for anew.
	minute, on := now.Truncate(time.Minute), now.Sub(back.from)-time.Since(back.since)
	if back.since.IsZero() || minute.Before(back.from) || on > Slack+time.Minute {
		*back = Back{since: time.Now(), from: minute}
	}
	if time.Since(back.since) < Stays || now.Before(madeAt) {
		return time.Time{}, false
	}
	return back.from, true
}

// Over lets go of it: the clock is right again, or what it did ahead is let go of.
func (back *Back) Over() { *back = Back{} }

// Watch finds a clock put back by itself, for what only has its next time
// written down: whether that lies too far ahead takes going through all of them,
// which is done once a clock was put back, and once after each start, which knows
// nothing of the clock before it. Its zero value is ready, and isn't for two at once.
type Watch struct {
	back Back
	// last is what the clock said as it was looked at last, and at when that was, as time passes.
	last, at time.Time
	looked   bool
	putOn    bool
}

// Look is called each time what comes again is looked at. It says whether to go
// through the next times now, and from which minute on they are to lie.
func (watch *Watch) Look(now, madeAt time.Time) (from time.Time, goes bool) {
	// What the clock says alone: two moments of one process are told apart by
	// the time that passed between them, which nothing puts back.
	now = now.Round(0)
	if watch.looked && Ahead(watch.last, now) {
		// Put back since the last look: waited for anew.
		watch.looked = false
		watch.back.Over()
	}
	watch.putOn = !watch.at.IsZero() && now.Sub(watch.last)-time.Since(watch.at) > Late
	watch.at = time.Now()
	if watch.last = now; watch.looked {
		return time.Time{}, false
	}
	if from, goes = watch.back.Found(now, madeAt); goes {
		watch.looked = true
		watch.back.Over()
	}
	return from, goes
}

// PutOn says whether the clock had gone on by far more than time did as it was
// looked at last: one that was behind is put right, or the computer slept.
func (watch *Watch) PutOn() bool { return watch.putOn }

// Age has a clock found put back be so for a while already, for tests.
func (watch *Watch) Age(by time.Duration) { watch.back.Age(by) }

// Age has it be found a while before it was, for tests.
func (back *Back) Age(by time.Duration) {
	if !back.since.IsZero() {
		back.since = back.since.Add(-by)
	}
}
