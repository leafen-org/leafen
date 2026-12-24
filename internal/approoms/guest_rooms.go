package approoms

import (
	"sync"
	"time"
)

// What an app's guests who came by its address may take of its rooms. Anyone
// who knows the address is one, and opens rooms: so the guests hold only a
// share of what an app and the server have of them, and the rest stays its
// people's; and one guest, and one place's guests together, only so many. What
// a guest hears never tells whether a room is there: they get a ticket for any
// name, and the one thing left to try is to come in by it. So a guest tries
// only so many names a minute, and a room that isn't listed has a name no one
// guesses.

const (
	// GuestRooms is how many rooms one guest keeps open at a time, and
	// PlaceRooms how many the guests of one place do together.
	GuestRooms = 2
	PlaceRooms = 10
	// PlaceKeptSeats is how many places of dropped guests of one place are
	// kept at a time in an app's rooms.
	PlaceKeptSeats = 10
	// GuestNames is how many different rooms' names one guest asks for in a
	// minute, and PlaceNames how many one place's guests do together.
	GuestNames = 10
	PlaceNames = 30
	// GuestSockets is how many sockets a guest by the app's address holds.
	GuestSockets = 10
)

// Counted is whom a guest's limits count them with besides themself — where
// they come from —, and how many times a place's number they have together.
type Counted struct {
	Key   string
	Times int
}

func (counted Counted) most(each int) int { return each * max(counted.Times, 1) }

// socketsMost is how many sockets whom a grant is holds at once.
func socketsMost(grant Grant) int {
	if grant.Open {
		return GuestSockets
	}
	return SocketsPerPerson
}

// guestsRoomLocked says why a guest can't open one more room, "" when they can.
func (hub *Hub) guestsRoomLocked(grant Grant, limits Limits) string {
	ofApp, looped, theirs, ofPlace := 0, 0, 0, map[string]int{}
	for name, stands := range hub.stands {
		if _, open := hub.owners[name]; !open || !stands.ByGuest {
			continue
		}
		if stands.looped {
			looped++
		}
		if stands.App != grant.App {
			continue
		}
		ofApp++
		if stands.Opener.Guest == grant.Sender.Guest {
			theirs++
		}
		for _, counted := range stands.counted {
			ofPlace[counted.Key]++
		}
	}
	switch {
	case ofApp >= (limits.Rooms+1)/2:
		return "The app's guests have as many rooms open as they may."
	case limits.Loop && looped >= hub.loopsMost/2:
		return "The server runs as many loops of guests' rooms as it may."
	case theirs >= GuestRooms:
		return "You have as many rooms open as a guest may."
	}
	for _, counted := range grant.Counted {
		if ofPlace[counted.Key] >= counted.most(PlaceRooms) {
			return "The guests where you are have as many rooms open as they may."
		}
	}
	return ""
}

// keptFullLocked says whether as many places of a place's dropped guests are
// kept in an app's rooms as may be.
func (hub *Hub) keptFullLocked(grant Grant) bool {
	if len(grant.Counted) == 0 {
		return false
	}
	kept := map[string]int{}
	for _, stands := range hub.stands {
		for _, seat := range stands.kept {
			if seat.grant.App != grant.App {
				continue
			}
			for _, counted := range seat.grant.Counted {
				kept[counted.Key]++
			}
		}
	}
	for _, counted := range grant.Counted {
		if kept[counted.Key] >= counted.most(PlaceKeptSeats) {
			return true
		}
	}
	return false
}

// Names counts the different names of rooms the guests of each place asked
// for in the minute.
type Names struct {
	mu      sync.Mutex
	asked   map[string]*namesAsked
	cleared time.Time
}

type namesAsked struct {
	since time.Time
	names map[string]bool
}

// NewNames makes an empty count.
func NewNames() *Names { return &Names{asked: map[string]*namesAsked{}} }

// Ask counts a guest's asking for a room by its name, whatever is there: once
// a minute for each name, for the guest and for each they are counted with.
// It says false, counting nothing, past what one of them may ask.
func (names *Names) Ask(guest string, counted []Counted, name string, now time.Time) bool {
	names.mu.Lock()
	defer names.mu.Unlock()
	if now.Sub(names.cleared) >= time.Minute {
		names.cleared = now
		for key, asked := range names.asked {
			if now.Sub(asked.since) >= time.Minute {
				delete(names.asked, key)
			}
		}
	}
	asks := map[string]int{"guest\x00" + guest: GuestNames}
	for _, each := range counted {
		asks["place\x00"+each.Key] = each.most(PlaceNames)
	}
	first := []*namesAsked{}
	for key, most := range asks {
		asked := names.asked[key]
		if asked == nil || now.Sub(asked.since) >= time.Minute {
			asked = &namesAsked{since: now, names: map[string]bool{}}
			names.asked[key] = asked
		}
		if asked.names[name] {
			continue
		}
		if len(asked.names) >= most {
			return false
		}
		first = append(first, asked)
	}
	for _, asked := range first {
		asked.names[name] = true
	}
	return true
}
