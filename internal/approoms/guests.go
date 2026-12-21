package approoms

import (
	"slices"
	"sync"
	"time"
)

// Where the guests' sessions of a server go, the page plugins' and the app
// platform's alike. A link is handed to as many as its maker likes, and a
// program that has it opens one session after another: so the server holds
// only so many at a time, and one link only a share of them — several times
// what its room takes of guests — which it keeps within by itself. When a
// link is at its share, or the server at its most, one more guest isn't
// refused for those who left: the one longest away from their room gives
// their place up — of that link, or of the fullest one on the server —, and
// a guest in their room never does. One link fills neither the server nor
// another app's links, and its own newcomers still come in.

const (
	// GuestSessionsMost is how many sessions a server holds at a time.
	GuestSessionsMost = 10_000
	// GuestSessionsPerLink is one link's share of them: five times the most
	// guests a room takes, for those who open it again and again.
	GuestSessionsPerLink = 500
	// GuestVisit is the longest a session lasts; a link that ends sooner ends it.
	GuestVisit = 2 * time.Hour
)

// GuestsSeen is when each guest who opened a session was last there, by
// their name (GuestName): in their room, or asking for something. It is of
// the running server alone; a guest it knows nothing of — it started again
// since — counts as away the longest.
type GuestsSeen struct {
	mu     sync.Mutex
	guests map[string]*guestSeen
}

type guestSeen struct {
	// sockets are how many the guest has in their room now, and last when
	// they were there, or asked for something, last.
	sockets int
	last    time.Time
}

// NewGuestsSeen makes an empty one.
func NewGuestsSeen() *GuestsSeen { return &GuestsSeen{guests: map[string]*guestSeen{}} }

// Saw notes a guest who opened their session, or asked for something, now.
func (seen *GuestsSeen) Saw(guest string, now time.Time) { seen.note(guest, 0, now) }

// Came notes a socket of a guest's in their room, until Left.
func (seen *GuestsSeen) Came(guest string, now time.Time) { seen.note(guest, 1, now) }

// Left notes that a socket Came noted is gone.
func (seen *GuestsSeen) Left(guest string, now time.Time) { seen.note(guest, -1, now) }

func (seen *GuestsSeen) note(guest string, sockets int, now time.Time) {
	seen.mu.Lock()
	defer seen.mu.Unlock()
	each := seen.guests[guest]
	if each == nil {
		each = &guestSeen{}
		seen.guests[guest] = each
	}
	each.sockets, each.last = max(each.sockets+sockets, 0), now
}

// Forget lets go of those whose session can't still stand, by when they were
// last there.
func (seen *GuestsSeen) Forget(now time.Time) {
	seen.mu.Lock()
	defer seen.mu.Unlock()
	for guest, each := range seen.guests {
		if each.sockets == 0 && now.Sub(each.last) > GuestVisit {
			delete(seen.guests, guest)
		}
	}
}

// LetGo are up to most of the guests given who are in no room now, whose
// sessions the caller ends: the one longest away first, and of those it
// knows nothing of the first given first.
func (seen *GuestsSeen) LetGo(guests []string, most int) []string {
	seen.mu.Lock()
	defer seen.mu.Unlock()
	last := func(guest string) time.Time {
		if each := seen.guests[guest]; each != nil {
			return each.last
		}
		return time.Time{}
	}
	away := []string{}
	for _, guest := range guests {
		if each := seen.guests[guest]; each == nil || each.sockets == 0 {
			away = append(away, guest)
		}
	}
	slices.SortStableFunc(away, func(one, other string) int { return last(one).Compare(last(other)) })
	away = away[:min(len(away), max(most, 0))]
	for _, guest := range away {
		delete(seen.guests, guest)
	}
	return away
}
