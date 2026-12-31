package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The making of links' files, however it is asked for: as someone makes a
// link or makes its file anew (a durable job, take_links_pack.go), or as one
// that follows its things is asked for after they changed. One file of a link
// is made at a time, and two of all links': a hundred asking at once are given
// the one made for the first. One that follows rests after each for three
// times as long as it took, so no link holds the server for more than a
// quarter of its time.

const (
	takeLinkPacksAtOnce = 2
	takeLinkRestLeast   = time.Second
	takeLinkRestMost    = 5 * time.Minute
)

// takeLinkPackTurn is one making: when it began, and once it is done how it ended.
type takeLinkPackTurn struct {
	began time.Time
	done  chan struct{}
	err   error
}

type takeLinkMaking struct {
	running, next *takeLinkPackTurn
	stop          context.CancelFunc
	rests         time.Time
}

type takeLinkPackers struct {
	mu    sync.Mutex
	links map[string]*takeLinkMaking
	slots chan struct{}
}

func newTakeLinkPackers() *takeLinkPackers {
	return &takeLinkPackers{links: map[string]*takeLinkMaking{}, slots: make(chan struct{}, takeLinkPacksAtOnce)}
}

var takeLinkPacks = newTakeLinkPackers()

// after is the making of a link's file that begins no earlier than since: the
// one under way where it did, else the one after it, which pack makes.
func (packs *takeLinkPackers) after(app core.App, id string, since time.Time, pack func(ctx context.Context, began time.Time) error) *takeLinkPackTurn {
	packs.mu.Lock()
	defer packs.mu.Unlock()
	link := packs.at(id)
	if link.running != nil && !link.running.began.Before(since) {
		return link.running
	}
	if link.next == nil {
		turn := &takeLinkPackTurn{done: make(chan struct{})}
		link.next = turn
		go func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					app.Logger().Error("a take link's file wasn't made", "linkId", id, "error", recovered)
				}
			}()
			packs.run(context.Background(), id, turn, true, pack)
		}()
	}
	return link.next
}

// now makes a link's file for a job, once none of its is being made.
func (packs *takeLinkPackers) now(ctx context.Context, id string, pack func(ctx context.Context, began time.Time) error) error {
	turn := &takeLinkPackTurn{done: make(chan struct{})}
	packs.run(ctx, id, turn, false, pack)
	return turn.err
}

func (packs *takeLinkPackers) run(ctx context.Context, id string, turn *takeLinkPackTurn, rests bool, pack func(ctx context.Context, began time.Time) error) {
	turn.err = errTakeLinkStopped
	defer close(turn.done)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	link := (*takeLinkMaking)(nil)
	for {
		if !packs.comes(ctx, id, rests) {
			packs.leave(id, turn)
			return
		}
		select {
		case packs.slots <- struct{}{}:
		case <-ctx.Done():
			packs.leave(id, turn)
			return
		}
		packs.mu.Lock()
		if link = packs.at(id); link.running == nil {
			break
		}
		// Another of this link's took its place while it waited for one among
		// all links': that one is waited for first.
		packs.mu.Unlock()
		<-packs.slots
	}
	defer func() { <-packs.slots }()
	turn.began = time.Now()
	link.running, link.stop = turn, stop
	if link.next == turn {
		link.next = nil
	}
	packs.mu.Unlock()
	defer func() {
		took := time.Since(turn.began)
		packs.mu.Lock()
		defer packs.mu.Unlock()
		link.running, link.stop = nil, nil
		link.rests = time.Now().Add(min(max(3*took, takeLinkRestLeast), takeLinkRestMost))
		for other, one := range packs.links {
			if one.running == nil && one.next == nil && time.Now().After(one.rests) {
				delete(packs.links, other)
			}
		}
	}()
	turn.err = pack(ctx, turn.began)
}

// comes waits until none of a link's files is being made and, where it rests
// between them, until it has; false where ctx ended first.
func (packs *takeLinkPackers) comes(ctx context.Context, id string, rests bool) bool {
	for {
		packs.mu.Lock()
		link := packs.at(id)
		before, wait := link.running, time.Until(link.rests)
		packs.mu.Unlock()
		if before == nil && (!rests || wait <= 0) {
			return true
		}
		ended, over := (<-chan struct{})(nil), (<-chan time.Time)(nil)
		if before != nil {
			ended = before.done
		} else {
			over = time.After(wait)
		}
		select {
		case <-ended:
		case <-over:
		case <-ctx.Done():
			return false
		}
	}
}

// at is how a link's making stands, begun anew where it was let go of since,
// having rested. The packers are held.
func (packs *takeLinkPackers) at(id string) *takeLinkMaking {
	link := packs.links[id]
	if link == nil {
		link = &takeLinkMaking{}
		packs.links[id] = link
	}
	return link
}

func (packs *takeLinkPackers) leave(id string, turn *takeLinkPackTurn) {
	packs.mu.Lock()
	defer packs.mu.Unlock()
	if link := packs.links[id]; link != nil && link.next == turn {
		link.next = nil
	}
}

// stop ends the making of a file whose link is turned off.
func (packs *takeLinkPackers) stop(id string) {
	packs.mu.Lock()
	defer packs.mu.Unlock()
	if link := packs.links[id]; link != nil && link.stop != nil {
		link.stop()
	}
}

// end stops every making, as the server stops: a job's is made once it is
// back, and one asked for by whoever asks then.
func (packs *takeLinkPackers) end() {
	packs.mu.Lock()
	defer packs.mu.Unlock()
	for _, link := range packs.links {
		if link.stop != nil {
			link.stop()
		}
	}
}

// errTakeLinkStopped is a making that ended before it was one.
var errTakeLinkStopped = errors.New("the link's file isn't being made any more")
