package app

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages visitors follow (public_content_follow.go), each read by one for
// all of them, however many: at once when something says it changed
// (public_content_follow_signals.go), and then no sooner than the rest its
// last read earned, so a page being typed in is read about once a second and
// a long one takes no more than a part of one core.

const (
	// publicContentFollowRest is the least time from one read of a followed
	// page to the next; one that took long rests publicContentFollowShare
	// times as long as it took.
	publicContentFollowRest  = 600 * time.Millisecond
	publicContentFollowShare = 4
	// publicContentFollowLater is when a page is read again after a change
	// somewhere in its workspace that nothing says is one of its own: a
	// name it mentions, a row's page it links to.
	publicContentFollowLater = 10 * time.Second
	// publicContentFollowStands is how often it is asked, with nothing
	// changed, whether the source still shows the page.
	publicContentFollowStands = 30 * time.Second
	// publicContentFollowFault is how long a page whose read failed waits.
	publicContentFollowFault = 5 * time.Second
	publicContentFollowLimit = 2 * time.Minute
	// publicContentFollowReads is how many followed pages are read at a time.
	publicContentFollowReads = 2
)

const publicContentFollowsStoreKey = "leafenPublicContentFollows"

var errPublicContentFollowDefect = errors.New("reading a followed public page stopped on a defect")

type publicContentFollows struct {
	app     core.App
	reading chan struct{}

	mu       sync.Mutex
	pages    map[publicContentFollowSource]*publicContentFollow
	visitors map[string]int
	total    int
	// changed are the pages whose graphs changed since the last look.
	changed map[string]struct{}
	looking bool
}

// publicContentFollow is one page followed through one source.
type publicContentFollow struct {
	source publicContentFollowSource
	wake   chan struct{}

	// Guarded by publicContentFollows.mu.
	workspaceID string
	// hearing are the visitors who have what shown is, waiting those whose
	// marks the next read is compared with.
	hearing map[*publicContentVisitor]struct{}
	waiting map[*publicContentVisitor]publicContentWaiting
	// readAt is when the page is to be read, zero for not; standsAt when it is
	// asked whether the source still shows it; rested the soonest next read.
	readAt, standsAt, rested time.Time
	// shown is what its last read showed; only its own reads change it.
	shown *publicContentShown

	// Its own reads' alone.
	record publicContentMark
}

// publicContentWaiting are the marks of what a visitor has of a page, and when
// they said so.
type publicContentWaiting struct {
	marks []string
	since time.Time
}

func publicContentFollowsOf(app core.App) *publicContentFollows {
	server := serverAppOf(app)
	return app.Store().GetOrSet(publicContentFollowsStoreKey, func() any {
		return &publicContentFollows{
			app: server, reading: make(chan struct{}, publicContentFollowReads),
			pages: map[publicContentFollowSource]*publicContentFollow{}, visitors: map[string]int{}, changed: map[string]struct{}{},
		}
	}).(*publicContentFollows)
}

// admit counts a visitor's socket against its address and the server until
// it is left.
func (follows *publicContentFollows) admit(holder string) (func(), bool) {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	if follows.total >= publicContentVisitorsMost || follows.visitors[holder] >= publicContentVisitorsAddress {
		return nil, false
	}
	follows.total++
	follows.visitors[holder]++
	return func() {
		follows.mu.Lock()
		defer follows.mu.Unlock()
		follows.total--
		if follows.visitors[holder]--; follows.visitors[holder] <= 0 {
			delete(follows.visitors, holder)
		}
	}, true
}

// follow has a visitor hear of a page from the marks they have of it: at once
// where they are of what its last read showed, since what changed after that
// has it read again, and else once it was read anew.
func (follows *publicContentFollows) follow(visitor *publicContentVisitor, source publicContentFollowSource, marks []string) {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	follow := follows.pages[source]
	if follow == nil {
		follow = &publicContentFollow{
			source: source, wake: make(chan struct{}, 1), standsAt: time.Now(),
			hearing: map[*publicContentVisitor]struct{}{}, waiting: map[*publicContentVisitor]publicContentWaiting{},
		}
		follows.pages[source] = follow
		go follows.run(follow)
	}
	delete(follow.hearing, visitor)
	delete(follow.waiting, visitor)
	if follow.shown != nil && follow.shown.agrees(marks) {
		follow.hearing[visitor] = struct{}{}
		visitor.say(publicContentWord(publicContentChange{PageID: source.pageID, Mark: follow.shown.mark}))
	} else {
		now := time.Now()
		follow.waiting[visitor] = publicContentWaiting{marks: slices.Clone(marks), since: now}
		follow.readBy(now)
	}
	if !follows.looking {
		follows.looking = true
		go follows.lookOn()
	}
}

// followed is how many pages besides this one a visitor hears of.
func (follows *publicContentFollows) followed(visitor *publicContentVisitor, besides string) int {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	count := 0
	for source, follow := range follows.pages {
		if source.pageID != besides && follow.has(visitor) {
			count++
		}
	}
	return count
}

func (follow *publicContentFollow) has(visitor *publicContentVisitor) bool {
	_, hears := follow.hearing[visitor]
	_, waits := follow.waiting[visitor]
	return hears || waits
}

// leave ends a visitor's following of a page, forget of every page.
func (follows *publicContentFollows) leave(visitor *publicContentVisitor, pageID string) {
	follows.leaveWhere(visitor, func(source publicContentFollowSource) bool { return source.pageID == pageID })
}

func (follows *publicContentFollows) forget(visitor *publicContentVisitor) {
	follows.leaveWhere(visitor, func(publicContentFollowSource) bool { return true })
}

func (follows *publicContentFollows) leaveWhere(visitor *publicContentVisitor, named func(publicContentFollowSource) bool) {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	for source, follow := range follows.pages {
		if named(source) && follow.has(visitor) {
			delete(follow.hearing, visitor)
			delete(follow.waiting, visitor)
			follow.woken()
		}
	}
}

func (follow *publicContentFollow) woken() {
	select {
	case follow.wake <- struct{}{}:
	default:
	}
}

// readBy has the page read at a time, or sooner where it was to be already,
// though not before it has rested. Called with the lock held.
func (follow *publicContentFollow) readBy(at time.Time) {
	if at.Before(follow.rested) {
		at = follow.rested
	}
	if follow.readAt.IsZero() || at.Before(follow.readAt) {
		follow.readAt = at
		follow.woken()
	}
}

// run reads a page as it is due until no one follows it.
func (follows *publicContentFollows) run(follow *publicContentFollow) {
	for {
		follows.mu.Lock()
		if len(follow.hearing)+len(follow.waiting) == 0 {
			follows.drop(follow)
			follows.mu.Unlock()
			return
		}
		now := time.Now()
		reads := !follow.readAt.IsZero() && !follow.readAt.After(now)
		stands := !follow.standsAt.After(now)
		due := follow.standsAt
		if !follow.readAt.IsZero() && follow.readAt.Before(due) {
			due = follow.readAt
		}
		if reads {
			follow.readAt = time.Time{}
		}
		follows.mu.Unlock()
		if !reads && !stands {
			timer := time.NewTimer(time.Until(due))
			select {
			case <-follow.wake:
			case <-timer.C:
			}
			timer.Stop()
			continue
		}
		err := errPublicContentFollowDefect
		runGuarded(follows.app, "public content follow", func() { err = follows.look(follow, reads) })
		if publicContentEnded(err) {
			follows.end(follow)
			return
		}
		if err != nil {
			follows.rest(follow, err)
		}
	}
}

// drop forgets a page, unless another follow took its place. Called with the
// lock held.
func (follows *publicContentFollows) drop(follow *publicContentFollow) {
	if follows.pages[follow.source] == follow {
		delete(follows.pages, follow.source)
	}
}

// end tells everyone who follows a page that its source shows it no more.
func (follows *publicContentFollows) end(follow *publicContentFollow) {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	follows.drop(follow)
	word := publicContentWord(publicContentChange{PageID: follow.source.pageID, Ended: true})
	for visitor := range follow.hearing {
		visitor.say(word)
	}
	for visitor := range follow.waiting {
		visitor.say(word)
	}
}

// look asks whether the source still shows the page and, where it is to be
// read or its name or look changed, reads it and tells who follows it.
func (follows *publicContentFollows) look(follow *publicContentFollow, reads bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), publicContentFollowLimit)
	defer cancel()
	follows.reading <- struct{}{}
	defer func() { <-follows.reading }()
	now := time.Now()
	stands, err := publicContentStandingOf(follows.app, follow.source, now.UTC())
	if err != nil {
		return err
	}
	reads = reads || stands.record != follow.record
	follows.mu.Lock()
	follow.workspaceID, follow.standsAt = stands.workspaceID, now.Add(publicContentFollowStands)
	if !stands.expires.IsZero() && stands.expires.Before(follow.standsAt) {
		follow.standsAt = stands.expires
	}
	follows.mu.Unlock()
	if !reads {
		return nil
	}
	// Its open room gathers typing for some seconds before it stores it.
	storeRoomTypingAhead(ctx, follows.app, follow.source.pageID)
	started := time.Now()
	reading, err := readPublicContentShown(ctx, follows.app, follow.source, follow.shown)
	if err != nil {
		return err
	}
	follow.record = stands.record
	rest := max(publicContentFollowRest, publicContentFollowShare*time.Since(started))
	follows.mu.Lock()
	before := follow.shown
	follow.shown = reading.shown
	follow.rested = started.Add(rest)
	// What changed while it was read has it read again once it has rested.
	if !follow.readAt.IsZero() && follow.readAt.Before(follow.rested) {
		follow.readAt = follow.rested
	}
	hearing := make([]*publicContentVisitor, 0, len(follow.hearing))
	if before != nil && before.mark != reading.shown.mark {
		for visitor := range follow.hearing {
			hearing = append(hearing, visitor)
		}
	}
	// One who came while it was read may have newer than this read shows: the next is theirs.
	waiting := map[*publicContentVisitor][]string{}
	for visitor, waits := range follow.waiting {
		if waits.since.Before(started) || reading.shown.agrees(waits.marks) {
			waiting[visitor] = waits.marks
			follow.hearing[visitor] = struct{}{}
			delete(follow.waiting, visitor)
		}
	}
	follows.mu.Unlock()
	follows.tell(follow.source.pageID, &reading, before, hearing, waiting)
	return nil
}

// tell says to those who heard of the page before what changed, and to those
// waiting whether what they have is what is shown, or else all of it.
func (follows *publicContentFollows) tell(
	pageID string, reading *publicContentReading, before *publicContentShown,
	hearing []*publicContentVisitor, waiting map[*publicContentVisitor][]string,
) {
	agree := publicContentWord(publicContentChange{PageID: pageID, Mark: reading.shown.mark})
	behind := []*publicContentVisitor{}
	for visitor, marks := range waiting {
		if reading.shown.agrees(marks) {
			visitor.say(agree)
		} else {
			behind = append(behind, visitor)
		}
	}
	if len(hearing) > 0 {
		follows.sayAll(hearing, reading.changeOrAgain(follows.app, pageID, before))
	}
	if len(behind) > 0 {
		follows.sayAll(behind, reading.changeOrAgain(follows.app, pageID, nil))
	}
}

func (follows *publicContentFollows) sayAll(visitors []*publicContentVisitor, change publicContentChange) {
	word := publicContentWord(change)
	for _, visitor := range visitors {
		visitor.say(word)
	}
	// What the change shows is on the source's record as a read's is; the
	// page itself was opened once, as it was read (read_log_sources.go).
	if change.Read != nil {
		shown := *change.Read
		shown.Page.ID = ""
		recordPublicContentReads(follows.app, shown)
	}
}

// rest has a page whose read failed for a fault of the server's asked for
// again a moment later.
func (follows *publicContentFollows) rest(follow *publicContentFollow, err error) {
	follows.app.Logger().Warn("a followed public page wasn't read", "error", err.Error())
	at := time.Now().Add(publicContentFollowFault)
	follows.mu.Lock()
	defer follows.mu.Unlock()
	follow.rested, follow.standsAt, follow.readAt = at, at, at
}
