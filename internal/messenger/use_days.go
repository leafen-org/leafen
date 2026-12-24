package messenger

import (
	"cmp"
	"context"
	"errors"
	"math/bits"
	"slices"
	"strings"
	"sync"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// The days' use as the analytics pages count it, put together a day at a
// time from the lines of daily_use: what a workspace, some workspaces or a
// whole organization did that day. A day that is over never changes, so once
// put together it is kept for the pages opened after, until another day is
// over; the first page of a day reads the days several at once.

// useScope is whose use is counted: some workspaces of an organization, or,
// naming none, all of it.
type useScope []string

func (scope useScope) key() string { return strings.Join(scope, " ") }

// Where use happens, as the pages say it: a public channel of one
// workspace or of several, a private one, a direct or group message.
const (
	usePublicOne = iota
	usePublicSeveral
	usePrivate
	useDirect
	usePlaces
)

// personUse is what a person did in a day: they are there if they did
// anything.
type personUse struct {
	User                               int64
	Posted, InChannels, Reacted, Files int32
}

// dayUse is what a scope did in a day: its people, by number, and what was
// written and read in each kind of place.
type dayUse struct {
	People         []personUse
	Posted, Viewed [usePlaces]int
	Files          int
}

// daysAtOnce is how many days are read side by side; daysKept how many are
// kept: a page's month, the month before it and the 28 days before those,
// for a few scopes.
const (
	daysAtOnce = 4
	daysKept   = 600
)

type useDay struct {
	org   string
	day   int64
	scope string
}

// useDays keeps the days put together.
type useDays struct {
	mu   sync.Mutex
	asOf int64
	kept map[useDay]*dayUse
	// channels are the periods' use of channels (analytics_channels.go).
	channelsAsOf int64
	channels     map[channelPeriod]map[int64]store.ChannelUse
}

// usePeople is whose conversations and people an organization's are, read
// once for all the days a page asks of.
type usePeople struct {
	places map[int64]store.UsePlace
	ever   map[int64][]string
}

// useOf is what each scope did on each day from one to another, both
// counted, by the scope's key and then the day.
func (w *web) useOf(ctx context.Context, me caller, from, to int64, scopes ...useScope) (map[string]map[int64]*dayUse, error) {
	org, answer := me.workspace.Org, map[string]map[int64]*dayUse{}
	missing := map[int64][]useScope{}
	w.useDays.mu.Lock()
	if last := w.lastWholeDay(); w.useDays.asOf != last || len(w.useDays.kept) > daysKept {
		w.useDays.asOf, w.useDays.kept = last, map[useDay]*dayUse{}
	}
	asOf := w.useDays.asOf
	for _, scope := range scopes {
		answer[scope.key()] = map[int64]*dayUse{}
		for day := from; day <= to; day++ {
			if kept := w.useDays.kept[useDay{org, day, scope.key()}]; kept != nil {
				answer[scope.key()][day] = kept
			} else {
				missing[day] = append(missing[day], scope)
			}
		}
	}
	w.useDays.mu.Unlock()
	if len(missing) == 0 {
		return answer, nil
	}
	whose := usePeople{}
	var err error
	if whose.places, err = me.data.UsePlaces(ctx, org); err != nil {
		return nil, err
	}
	if whose.ever, err = me.data.EverIn(ctx, org); err != nil {
		return nil, err
	}
	days := make([]int64, 0, len(missing))
	for day := range missing {
		days = append(days, day)
	}
	var mu sync.Mutex
	err = eachDay(ctx, days, func(ctx context.Context, day int64) error {
		found, err := whose.dayOf(ctx, me.data, day, missing[day])
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		for at, scope := range missing[day] {
			answer[scope.key()][day] = found[at]
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	w.useDays.mu.Lock()
	defer w.useDays.mu.Unlock()
	if w.useDays.asOf == asOf {
		for day, scopes := range missing {
			for _, scope := range scopes {
				w.useDays.kept[useDay{org, day, scope.key()}] = answer[scope.key()][day]
			}
		}
	}
	return answer, nil
}

// errDaysCut is a day whose reading was cut short.
var errDaysCut = errors.New("a day's use wasn't read to its end")

// eachDay does something of each day, a few of them side by side, and
// stops at the first that fails.
func eachDay(ctx context.Context, days []int64, do func(context.Context, int64) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	next, done := make(chan int64), make(chan error, daysAtOnce)
	for range daysAtOnce {
		guard.Go("analytics", func() {
			err := errDaysCut
			defer func() {
				if err != nil {
					stop()
				}
				done <- err
			}()
			for day := range next {
				if failed := do(ctx, day); failed != nil {
					err = failed
					return
				}
			}
			err = nil
		})
	}
	for _, day := range days {
		select {
		case next <- day:
		case <-ctx.Done():
		}
	}
	close(next)
	var first error
	for range daysAtOnce {
		first = cmp.Or(first, <-done)
	}
	return cmp.Or(first, ctx.Err())
}

// dayOf puts a day together for each scope.
func (whose usePeople) dayOf(ctx context.Context, data *store.Store, day int64, scopes []useScope) ([]*dayUse, error) {
	found, people := make([]*dayUse, len(scopes)), make([]map[int64]*personUse, len(scopes))
	for at := range scopes {
		found[at], people[at] = &dayUse{}, map[int64]*personUse{}
	}
	err := data.EachUse(ctx, day, func(row store.UseRow) {
		place, known := whose.places[row.Conversation]
		if !known && row.Conversation != 0 {
			return
		}
		where, in := useDirect, place.Workspaces
		switch {
		case place.Kind == "public" && (place.OrgWide || len(place.Workspaces) > 1):
			where = usePublicSeveral
		case place.Kind == "public":
			where = usePublicOne
		case place.Kind == "private":
			where = usePrivate
		default:
			// A direct message, or a file added outside a conversation, is
			// its person's: use of each of the workspaces they were in.
			in = whose.ever[row.User]
		}
		for at, scope := range scopes {
			if len(scope) == 0 {
				if len(in) == 0 && !place.OrgWide {
					continue
				}
			} else if !place.OrgWide && !slices.ContainsFunc(in, func(one string) bool { return slices.Contains(scope, one) }) {
				continue
			}
			one := people[at][row.User]
			if one == nil {
				one = &personUse{User: row.User}
				people[at][row.User] = one
			}
			one.Posted += int32(row.Posted)
			one.Reacted += int32(row.Reacted)
			one.Files += int32(row.Files)
			found[at].Files += row.Files
			if row.Conversation == 0 {
				continue
			}
			if where != useDirect {
				one.InChannels += int32(row.Posted)
			}
			found[at].Posted[where] += row.Posted
			if row.Viewed {
				found[at].Viewed[where]++
			}
		}
	})
	for at := range scopes {
		for _, one := range people[at] {
			found[at].People = append(found[at].People, *one)
		}
		slices.SortFunc(found[at].People, func(a, b personUse) int { return cmp.Compare(a.User, b.User) })
	}
	return found, err
}

// peopleSet is a set of people, each by their place in a list of them.
type peopleSet []uint64

func (set peopleSet) add(at int) { set[at/64] |= 1 << (at % 64) }

// including is the set with someone in it, grown to hold them.
func (set peopleSet) including(at int) peopleSet {
	for len(set) <= at/64 {
		set = append(set, 0)
	}
	set.add(at)
	return set
}

func (set peopleSet) with(more peopleSet) {
	for at := range set {
		set[at] |= more[at]
	}
}

func (set peopleSet) count() int {
	count := 0
	for _, word := range set {
		count += bits.OnesCount64(word)
	}
	return count
}

// activeDays are who was active on each day, and who wrote, among the people
// counted.
type activeDays struct {
	from          int64
	active, wrote []peopleSet
}

// activeOf reads the days' people into sets, those counted alone.
func activeOf(used map[int64]*dayUse, from, to int64, counted func(user int64) bool) activeDays {
	places := map[int64]int{}
	for day := from; day <= to; day++ {
		for _, one := range used[day].People {
			if _, known := places[one.User]; !known && counted(one.User) {
				places[one.User] = len(places)
			}
		}
	}
	size := len(places)/64 + 1
	days := activeDays{from: from}
	for day := from; day <= to; day++ {
		active, wrote := make(peopleSet, size), make(peopleSet, size)
		for _, one := range used[day].People {
			if at, known := places[one.User]; known {
				active.add(at)
				if one.Posted > 0 {
					wrote.add(at)
				}
			}
		}
		days.active, days.wrote = append(days.active, active), append(days.wrote, wrote)
	}
	return days
}

// over is how many were active, and how many wrote, in the days of a length
// that end on one.
func (days activeDays) over(day, length int64) (active, wrote int) {
	if len(days.active) == 0 {
		return 0, 0
	}
	seen, said := make(peopleSet, len(days.active[0])), make(peopleSet, len(days.active[0]))
	for at := max(day-length+1, days.from); at <= day; at++ {
		seen.with(days.active[at-days.from])
		said.with(days.wrote[at-days.from])
	}
	return seen.count(), said.count()
}
