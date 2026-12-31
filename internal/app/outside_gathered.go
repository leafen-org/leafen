package app

import (
	"context"
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A call that makes several pages, each with its look and its body, sends to
// as many places as they name. It is asked about once, before any is made:
// asked page by page it would wait for as many answers, and a page made before
// the last of them would stand there half done.

// shows says a place is one or more addresses a page has a screen ask by
// itself: found again in other groups, they are the ones told.
func (going outsideGoing) shows() bool {
	return going.Kind == outsideWeb && going.ServiceID == "" && (going.Tool == outsideToolReached || going.Tool == "" && !going.named)
}

// writingGoesOutside is goesOutside for what a call writes: one that gathers
// keeps where that goes for its one question. What the server itself sends at
// once is never gathered: it is asked about before it goes.
func writingGoesOutside(app core.App, goings ...outsideGoing) error {
	turn := pageHistoryConnectionOf(app).outside
	if turn == nil || turn.way != "" || !turn.gathering() {
		return goesOutside(app, goings...)
	}
	asked, allows, err := askedOutside(app, turn.authority.ConnectionID, turn, goings)
	if err != nil {
		return err
	}
	turn.mu.Lock()
	defer turn.mu.Unlock()
	turn.gathered = append(turn.gathered, asked...)
	// What it has a yes to may be named again in other groups than here.
	turn.told = append(turn.told, allows...)
	return nil
}

func (turn *outsideTurn) gathering() bool {
	turn.mu.Lock()
	defer turn.mu.Unlock()
	return turn.gathers
}

// gatherOutside has a call that makes several things from one request check
// what all of them write before it makes any: ask, once all are checked, is
// one question of every place they would send to, so that one yes makes them.
// The caller defers done, for a call that stops at a check.
func gatherOutside(ctx context.Context) (ask func(app core.App) error, done func()) {
	turn := outsideTurnOf(ctx)
	if turn == nil {
		return func(core.App) error { return nil }, func() {}
	}
	set := func(gathers bool) []outsideGoing {
		turn.mu.Lock()
		defer turn.mu.Unlock()
		gathered := turn.gathered
		turn.gathers, turn.gathered = gathers, nil
		return gathered
	}
	set(true)
	return func(app core.App) error {
		gathered := shownTogether(set(false))
		if err := goesOutside(app, gathered...); err != nil {
			return err
		}
		turn.tell(gathered...)
		return nil
	}, func() { set(false) }
}

// shownTogether is goings with the addresses a screen asks as one of them,
// where they are more than a line each.
func shownTogether(goings []outsideGoing) []outsideGoing {
	all, others := []string{}, []outsideGoing{}
	for _, going := range goings {
		if going.shows() && (going.Tool == outsideToolReached || going.Says == outsideGoingTo(outsideWeb, outsideSaysShows, going.Places[0]).Says) {
			all = append(all, going.Places...)
		} else {
			others = append(others, going)
		}
	}
	slices.Sort(all)
	if all = slices.Compact(all); len(all) <= reachedEach {
		return goings
	}
	at := addressesSaid(all, 0)
	return append([]outsideGoing{{Kind: outsideWeb, Tool: outsideToolReached, Places: all,
		Says: mcpWords{fmt.Sprintf(outsideSaysShowsAll[0], len(all), at), fmt.Sprintf(outsideSaysShowsAll[1], len(all), at)}}}, others...)
}
