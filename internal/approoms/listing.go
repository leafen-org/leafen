package approoms

import (
	"cmp"
	"errors"
	"slices"
	"time"
	"unicode/utf8"
)

// The list of an app's open rooms, for its screen to show whoever may join
// one: only the rooms its worker listed, by the word it says of each, and
// nothing of who is in them. A room starts unlisted, and one no one is in now
// is left out: whoever joined it would sit alone.

const (
	// AboutMost is the most characters, Unicode code points, of what a worker
	// says of a room in the list.
	AboutMost = 200
	// ListingsPerMinute is how often a worker changes what the list says of a
	// room; saying the same again counts for nothing.
	ListingsPerMinute = 60
	// ListedMost is how many rooms one reading of the list has, the latest
	// opened first.
	ListedMost = 200
)

// What refuses a change of a room's listing.
var (
	ErrAboutLong   = errors.New("what the list says of a room is at most 200 characters")
	ErrListingBusy = errors.New("the room's listing changed 60 times this minute: it stays as it is, try again later")
	ErrNoRoom      = errors.New("the room isn't open")
)

// Listed is a room as the list has it: its name, how many more of whoever
// asks it takes, and what the app's worker says of it.
type Listed struct {
	Room  string `json:"room"`
	Left  int    `json:"left"`
	About string `json:"about"`
}

// List has a room in the list, or not, with what the worker says of it; with
// ErrListingBusy goes how long until it may be changed again.
func (hub *Hub) List(name string, listed bool, about string, now time.Time) (time.Duration, error) {
	if utf8.RuneCountInString(about) > AboutMost {
		return 0, ErrAboutLong
	}
	hub.mu.Lock()
	stands := hub.stands[name]
	switch _, open := hub.owners[name]; {
	case !open || stands == nil:
		hub.mu.Unlock()
		return 0, ErrNoRoom
	case stands.Listed == listed && stands.About == about:
		hub.mu.Unlock()
		return 0, nil
	}
	if now.Sub(stands.since) >= time.Minute {
		stands.changes, stands.since = 0, now
	}
	if stands.changes >= ListingsPerMinute {
		wait := stands.since.Add(time.Minute).Sub(now)
		hub.mu.Unlock()
		return wait, ErrListingBusy
	}
	stands.changes++
	stands.Listed, stands.About = listed, about
	hub.mu.Unlock()
	if hub.Changed != nil {
		hub.Changed(name)
	}
	return 0, nil
}

// Listed says whether the list of open rooms has a room now, for anyone to read.
func (hub *Hub) Listed(name string) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	stands := hub.stands[name]
	return stands != nil && stands.Listed && hub.peers[name] > 0
}

// ListOf are an app's listed rooms that take one more person, or one more guest.
func (hub *Hub) ListOf(app, space string, limits Limits, guest bool) []Listed {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	found := []*standing{}
	left := map[*standing]int{}
	for name, stands := range hub.stands {
		if stands.App != app || stands.Space != space || !stands.Listed || hub.peers[name] == 0 {
			continue
		}
		people, guests := hub.takenLocked(name)
		free := limits.People - people
		if guest {
			free = min(free, limits.Guests-guests)
		}
		if free > 0 {
			found, left[stands] = append(found, stands), free
		}
	}
	slices.SortFunc(found, func(one, other *standing) int {
		return cmp.Or(other.Opened.Compare(one.Opened), cmp.Compare(one.Room, other.Room))
	})
	rooms := []Listed{}
	for _, stands := range found[:min(len(found), ListedMost)] {
		rooms = append(rooms, Listed{Room: stands.Room, Left: left[stands], About: stands.About})
	}
	return rooms
}
