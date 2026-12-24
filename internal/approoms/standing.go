package approoms

import (
	"fmt"
	"slices"
	"time"

	"leafen.org/leafen/internal/tryapps"
)

// A room as it stands, besides who is in it: who opened it, what the lists of
// open rooms say of it, and the places kept in it. A connection drops for a
// moment all the time — a phone goes to another app to send a link and back, a
// computer sleeps, a network changes — and the screen comes back by itself; so
// the place of someone whose connection dropped is kept for them for PlaceKept:
// it counts as taken, and a room no one else is in stands on for them, its loop
// running. One who left, whose screen closed the connection, keeps none. The
// server may not know yet that a connection dropped: the screen that comes back
// names the ticket it came in by before, and takes its place from that one.

const (
	// PlaceKept is how long the place of someone whose connection dropped is
	// kept for them.
	PlaceKept = time.Minute
	// RoomsRestored is how long after it starts a server holds what the rooms
	// were as it stopped, for those who come back to them.
	RoomsRestored = 2 * time.Minute
	// beenMost is how many who were in a room it remembers, to let them back.
	beenMost = 1000
)

// Stands is a room as it stands, for a server to keep through its restart:
// the app, its place and name, who opened it — one of the app's guests by its
// address, or anyone else —, and whether and how it is listed.
type Stands struct {
	App, Space, Room string
	Opener           Sender
	ByGuest          bool
	Listed           bool
	About            string
	Opened           time.Time
}

type standing struct {
	Stands
	// counted is whom a room a guest opened counts against.
	counted []Counted
	// looped says the room's app keeps a loop in it.
	looped bool
	kept   []*keptSeat
	// in is how many connections to the room each person or guest has, by
	// whose they are: a loop asks at every turn whether its opener is there.
	in map[string]int
	// strangers is how many connections of theirs are in it (Grant.Strange).
	strangers int
	// been are those who were in the room, whom a screen that comes back is one of.
	been map[string]bool
	// changes and since are how often its listing changed in this minute.
	changes int
	since   time.Time
}

// keptSeat is a place kept for someone whose connection dropped.
type keptSeat struct {
	name  string
	grant Grant
	over  *time.Timer
}

// takenLocked is how many places of a room are taken, and by guests: those in
// it, and those kept.
func (hub *Hub) takenLocked(name string) (people, guests int) {
	people, guests = hub.peers[name], hub.guests[name]
	if stands := hub.stands[name]; stands != nil {
		people += len(stands.kept)
		for _, seat := range stands.kept {
			if seat.grant.Guest() {
				guests++
			}
		}
	}
	return people, guests
}

// placeLocked is the place in a room of whom a grant is: the socket their
// screen came in by before, which the server doesn't know has dropped, or the
// place kept for them; neither for one who has none.
func (hub *Hub) placeLocked(name string, grant Grant) (dropped *socket, kept *keptSeat) {
	if grant.Again != "" {
		for held := range hub.sockets {
			if held.ticket == grant.Again && held.name == name && held.grant.whose() == grant.whose() {
				return held, nil
			}
		}
	}
	if stands := hub.stands[name]; stands != nil {
		for _, seat := range stands.kept {
			if seat.grant.whose() == grant.whose() {
				return nil, seat
			}
		}
	}
	return nil, nil
}

// enter lets a socket into its room: to the place of theirs it has, or to one
// that is free. It says whether it is the first there now.
func (hub *Hub) enter(held *socket, limits Limits) (first bool, err error) {
	name, grant, whose := held.name, held.grant, held.grant.whose()
	hub.mu.Lock()
	defer func() {
		hub.mu.Unlock()
		if first && hub.Changed != nil {
			hub.Changed(name)
		}
	}()
	dropped, kept := hub.placeLocked(name, grant)
	stands := hub.stands[name]
	if dropped == nil && kept == nil {
		if grant.Again != "" && stands == nil && !hub.restoringLocked() {
			return false, ErrOver
		}
		if reason := hub.refusalLocked(name, grant.App, limits, grant.Guest()); reason != "" {
			return false, fmt.Errorf("%w: %s", ErrRefused, reason)
		}
		_, was := hub.restored[name]
		if people, _ := hub.takenLocked(name); people == 0 && stands == nil && !was && grant.Open {
			if reason := hub.guestsRoomLocked(grant, limits); reason != "" {
				return false, fmt.Errorf("%w: %s", ErrRefused, reason)
			}
		}
	}
	if dropped != nil {
		hub.outLocked(dropped)
		defer func() { go dropped.close() }()
	}
	if !hub.heldLocked(whose, socketsMost(grant)) {
		return false, ErrTooMany
	}
	if kept != nil {
		hub.freeLocked(kept)
	}
	if stands == nil {
		stands = hub.opensLocked(name, grant, limits)
	}
	if len(stands.been) < beenMost {
		stands.been[whose] = true
	}
	stands.in[whose]++
	if grant.Strange {
		stands.strangers++
	}
	hub.peers[name]++
	first = hub.peers[name] == 1
	if first && limits.Loop {
		hub.holdLoopLocked(name)
	}
	hub.sockets[held] = grant
	if grant.Guest() {
		hub.guests[name]++
	}
	hub.owners[name] = grant
	return first, nil
}

// opensLocked makes what stands of a room that opens, by its first person —
// or, soon after the server started, as it stood when it stopped.
func (hub *Hub) opensLocked(name string, grant Grant, limits Limits) *standing {
	stands := &standing{Stands: Stands{App: grant.App, Space: grant.Space, Room: grant.Room,
		Opener: Sender{Person: grant.Sender.Person, Guest: grant.Sender.Guest}, ByGuest: grant.Open, Opened: tryapps.Now()},
		counted: grant.Counted, looped: limits.Loop, in: map[string]int{}, been: map[string]bool{}}
	if was, held := hub.restored[name]; held && hub.restoringLocked() {
		stands.Stands, stands.counted = was, nil
		delete(hub.restored, name)
	}
	hub.stands[name] = stands
	return stands
}

// outLocked takes a socket out of its room's counts, once.
func (hub *Hub) outLocked(held *socket) {
	if held.gone {
		return
	}
	held.gone = true
	hub.peers[held.name]--
	hub.leftLocked(held.grant.whose())
	delete(hub.sockets, held)
	if stands := hub.stands[held.name]; stands != nil {
		if stands.in[held.grant.whose()]--; stands.in[held.grant.whose()] <= 0 {
			delete(stands.in, held.grant.whose())
		}
		if held.grant.Strange {
			stands.strangers--
		}
	}
	if held.grant.Guest() {
		if hub.guests[held.name]--; hub.guests[held.name] <= 0 {
			delete(hub.guests, held.name)
		}
	}
}

// leave lets a socket that ended out of its room, keeping its place where its
// connection dropped, and closes the room once no one is in it nor comes back.
func (hub *Hub) leave(held *socket) {
	hub.mu.Lock()
	closed := []closedRoom{}
	if !held.gone {
		hub.outLocked(held)
		if held.lost() {
			closed = hub.keepLocked(held)
		}
	}
	closed = append(closed, hub.closeLocked(held.name)...)
	hub.mu.Unlock()
	hub.told(closed)
}

// keepLocked keeps the place of someone whose connection dropped. A guest has
// one kept, their latest, and those of one place only so many: coming in and
// dropping again and again takes no more of a room's places than that.
func (hub *Hub) keepLocked(held *socket) []closedRoom {
	stands := hub.stands[held.name]
	if stands == nil {
		return nil
	}
	closed := []closedRoom{}
	if held.grant.Guest() {
		whose := held.grant.whose()
		closed = hub.letGoLocked(func(seat *keptSeat) bool { return seat.grant.whose() == whose })
		if hub.keptFullLocked(held.grant) {
			return closed
		}
	}
	seat := &keptSeat{name: held.name, grant: held.grant}
	seat.over = time.AfterFunc(PlaceKept, func() {
		hub.mu.Lock()
		closed := hub.letGoLocked(func(each *keptSeat) bool { return each == seat })
		hub.mu.Unlock()
		hub.told(closed)
	})
	stands.kept = append(stands.kept, seat)
	return closed
}

// freeLocked takes a kept place back, as its person has come.
func (hub *Hub) freeLocked(seat *keptSeat) {
	seat.over.Stop()
	if stands := hub.stands[seat.name]; stands != nil {
		stands.kept = slices.DeleteFunc(stands.kept, func(each *keptSeat) bool { return each == seat })
	}
}

// letGoLocked lets go of the kept places ends says end, and answers the rooms
// that closed with them.
func (hub *Hub) letGoLocked(ends func(*keptSeat) bool) []closedRoom {
	closed := []closedRoom{}
	for name, stands := range hub.stands {
		before := len(stands.kept)
		for _, seat := range slices.Clone(stands.kept) {
			if ends(seat) {
				hub.freeLocked(seat)
			}
		}
		if len(stands.kept) < before {
			closed = append(closed, hub.closeLocked(name)...)
		}
	}
	return closed
}

// closedRoom is a room that closed, and the grant its latest person came by.
type closedRoom struct {
	name  string
	grant Grant
}

// closeLocked closes a room no one is in and no place is kept in. What stands
// of it goes with it — or, where its loop still runs, told to stop, with that:
// one who comes meanwhile takes the loop back, and the room is as it was.
func (hub *Hub) closeLocked(name string) []closedRoom {
	if people, _ := hub.takenLocked(name); people > 0 {
		return nil
	}
	delete(hub.peers, name)
	owner, open := hub.owners[name]
	if !open {
		return nil
	}
	delete(hub.owners, name)
	hub.forgetLocked(name)
	return []closedRoom{{name: name, grant: owner}}
}

// forgetLocked forgets what stood of a room that closed and has no loop.
func (hub *Hub) forgetLocked(name string) {
	if _, looped := hub.loops[name]; looped {
		return
	}
	if _, open := hub.owners[name]; !open {
		delete(hub.stands, name)
	}
}

// told tells of the rooms that closed.
func (hub *Hub) told(closed []closedRoom) {
	for _, each := range closed {
		if hub.Emptied != nil {
			hub.Emptied(each.name, each.grant)
		}
		if hub.Changed != nil {
			hub.Changed(each.name)
		}
	}
}

// Standing is a room as it stands now, false for one that doesn't.
func (hub *Hub) Standing(name string) (Stands, bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	stands := hub.stands[name]
	if _, open := hub.owners[name]; !open || stands == nil {
		return Stands{}, false
	}
	return stands.Stands, true
}

// Opener is who opened a room, by their ID alone, the same until it closes,
// and whether they are there (Inside); false for a room that isn't.
func (hub *Hub) Opener(name string) (opener Sender, here, stood bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	stands := hub.stands[name]
	if stands == nil {
		return Sender{}, false, false
	}
	return stands.Opener, hub.insideLocked(name, stands.Opener), true
}

// Strangers says whether someone is in a room whom no one who uses the app
// invited (Grant.Strange).
func (hub *Hub) Strangers(name string) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	stands := hub.stands[name]
	return stands != nil && stands.strangers > 0
}

// Inside says whether a person or a guest is in a room: connected to it, or
// their place there kept for them.
func (hub *Hub) Inside(name string, who Sender) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.insideLocked(name, who)
}

func (hub *Hub) insideLocked(name string, who Sender) bool {
	whose, stands := WaitingKey(who.Person, who.Guest), hub.stands[name]
	return whose != "" && stands != nil && (stands.in[whose] > 0 || slices.ContainsFunc(stands.kept, func(seat *keptSeat) bool { return seat.grant.whose() == whose }))
}

// Returns says whether whom a grant is may come back to a room their
// connection dropped from: it stands and they were in it, or the server has
// just started, whose rooms open again as people come back. Someone who was
// never in it hears no, whether it stands or not.
func (hub *Hub) Returns(name string, grant Grant) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if hub.restoringLocked() {
		return true
	}
	_, open := hub.owners[name]
	stands := hub.stands[name]
	return open && stands != nil && stands.been[grant.whose()]
}

// Restore gives a server that starts the rooms that stood as it stopped: each
// is as it was for whoever comes back to it first, within RoomsRestored.
func (hub *Hub) Restore(rooms []Stands, now time.Time) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	hub.restored, hub.restoring = map[string]Stands{}, now.Add(RoomsRestored)
	for _, room := range rooms {
		hub.restored[Name(room.App, room.Space, room.Room)] = room
	}
}

// restoringLocked says whether the server still waits for those who come back
// to the rooms that stood as it stopped.
func (hub *Hub) restoringLocked() bool {
	if hub.restoring.IsZero() {
		return false
	}
	if tryapps.Now().Before(hub.restoring) {
		return true
	}
	hub.restored, hub.restoring = map[string]Stands{}, time.Time{}
	return false
}
