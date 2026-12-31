// Package sendroom bounds what this computer holds of answers on their way.
//
// What a program writes to a connection waits in the system until the other
// end takes it, in memory every program of the computer shares, and a system
// lets each connection have megabytes of it. It stays there after the program
// closed the connection, too, for as long as the other end answers at all.
//
// Whoever listens where people reach the server wraps its listener in Keep.
// Each connection then has little of its own waiting until it is read, and
// what all of them have waiting is counted together, those already closed
// among them: where it is as much as there is room for (Allow), what more is
// written waits for some of it to be taken, and a connection whose reader took
// nothing for a while is let go, the longest first. One that is read goes as
// fast as from the system alone, however many are read at once, and where
// others hold all the room, as fast as its reader takes what it has.
//
// A program of this same computer that reads is a proxy as a rule, and what it
// has not read is in this computer's memory too. Where the system tells how
// much that is, it is counted with the rest (neighbors_darwin.go).
package sendroom

import (
	"cmp"
	"errors"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// share is what one connection may have waiting of its own at first; it is
	// widened as it is read (widen).
	share = 128 << 10
	// piece is how much is written at once, so that what a slow reader takes is
	// seen as they take it, and sliver to one whose reader took little yet where
	// half as much again waits as there is room for: a connection that holds
	// nothing has its first whatever the others hold, and thousands opened to be
	// left unread would have that many.
	piece  = 32 << 10
	sliver = 8 << 10
	// mostUnsaid is what all connections may have waiting until Allow says.
	mostUnsaid = 256 << 20
	// lookEvery is how often what waits is counted anew while there is no room,
	// less often where that takes more than a part of the time, lookPart.
	lookEvery = 10 * time.Millisecond
	lookPart  = 5
	// gone is how long a reader took nothing for when their connection is let
	// go as soon as there is no room. Where there was none for as long as stuck
	// and those who take nothing have more than half of it, it is goneStuck, and
	// goneOver from where a quarter more waits than there is room for till a
	// quarter of it is free; and twice as long as they took nothing before, for
	// one who takes some now and then (still).
	gone      = 20 * time.Second
	stuck     = time.Second
	goneStuck = 10 * time.Second
	goneOver  = 5 * time.Second
	// lingers is how long a closed connection goes on waiting for a reader who
	// takes nothing of what it still has for them.
	lingers = time.Minute
)

// all is what every connection of this process holds.
var all = newRoom(min(mostUnsaid, mostHere()))

// Allow says how many bytes the connections may have waiting together, where
// the system has as much for all that every program sends.
func Allow(bytes int64) { all.most.Store(min(bytes, mostHere())) }

// Keep has what a listener's connections hold of what no one takes bounded.
// One that is no TCP connection of this computer's own goes on as it came.
func Keep(listener net.Listener) net.Listener { return &kept{listener, all} }

type kept struct {
	net.Listener
	room *room
}

func (door *kept) Accept() (net.Conn, error) {
	conn, err := door.Listener.Accept()
	if err != nil {
		return conn, err
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		return door.room.enter(tcp), nil
	}
	return conn, nil
}

// room is what is held, and who waits for some of it.
type room struct {
	most atomic.Int64
	// held is the sum of what every connection counts as its own.
	held atomic.Int64

	mu    sync.Mutex
	conns map[*conn]struct{}
	// queue are the writes that wait for room, the first to come first; looking
	// is whether look goes on.
	queue   []*waiter
	looking bool
	// recounted is when all was last counted anew while there was room (roomy).
	recounted time.Time
	// asked is when the system was last asked of the connections to programs of
	// this same computer (ask), and asking how long it took to say.
	asked  time.Time
	asking time.Duration
}

// waiter is a write that waits for room, and how much its connection's reader
// had taken when it came to wait.
type waiter struct {
	of          *conn
	need, taken int64
	done        chan error
}

func newRoom(most int64) *room {
	made := &room{conns: map[*conn]struct{}{}}
	made.most.Store(most)
	return made
}

func (room *room) enter(tcp *net.TCPConn) net.Conn {
	raw, err := tcp.SyscallConn()
	if err != nil {
		return tcp
	}
	one := &conn{TCPConn: tcp, raw: raw, room: room, share: share}
	one.since.Store(time.Now().UnixNano())
	one.hold(one.share)
	one.meet()
	room.mu.Lock()
	room.conns[one] = struct{}{}
	room.mu.Unlock()
	return one
}

func (room *room) leave(one *conn) {
	room.mu.Lock()
	delete(room.conns, one)
	room.mu.Unlock()
	one.count(0)
}

// take counts what is about to be written as held, once there is room for it.
// A connection that holds nothing has its first piece whatever the others
// hold: a short answer waits for no one.
func (room *room) take(one *conn, need int64) error {
	one.counted.Add(need)
	if room.held.Add(need) <= room.most.Load() {
		return nil
	}
	one.counted.Add(-need)
	room.held.Add(-need)
	var wait *waiter
	if one.soon() {
		one.counted.Add(need)
		room.held.Add(need)
	} else {
		wait = &waiter{of: one, need: need, taken: one.taken.Load(), done: make(chan error, 1)}
	}
	room.mu.Lock()
	if wait != nil {
		room.queue = append(room.queue, wait)
	}
	if !room.looking {
		room.looking = true
		go room.look()
	}
	room.mu.Unlock()
	if wait == nil {
		return nil
	}
	return <-wait.done
}

// soon is whether its reader took all that waits, and so has its next piece
// whatever the others hold: looked at a few times where a system lets that be
// (glances), as one who reads takes a piece in no time.
func (one *conn) soon() bool {
	for wait, tries := glance, 0; ; wait, tries = wait*2, tries+1 {
		if one.look(time.Now()); one.nothing() {
			return true
		}
		if tries >= glances {
			return false
		}
		time.Sleep(wait)
	}
}

// look counts what is held anew for as long as there is no room, lets the
// writes that wait go on as there is, and has the connections no one reads
// make it.
func (room *room) look() {
	var short time.Time
	after := goneStuck
	for rest := lookEvery; ; {
		time.Sleep(rest)
		room.ask(time.Now(), false)
		room.mu.Lock()
		now := time.Now()
		for one := range room.conns {
			one.look(now)
		}
		room.admit(now)
		held, most := room.held.Load(), room.most.Load()
		if len(room.queue) == 0 && held <= most {
			room.looking = false
			room.mu.Unlock()
			return
		}
		if held > most+most/4 {
			after = goneOver
		} else if held <= most/4*3 {
			after = goneStuck
		}
		var cut []*conn
		if held+piece <= most {
			short = time.Time{}
		} else {
			if short.IsZero() {
				short = now
			}
			cut = room.unread(now, gone, held-most/4*3)
			// Many who read fill it too, and some of them stop for a moment, as over
			// a poor line: they are let go sooner only where those who take nothing
			// have more than half of it.
			if now.Sub(short) >= stuck {
				if quiet := room.quiet(now, after); quiet > most/2 {
					cut = room.unread(now, after, quiet-most/4)
				}
			}
		}
		room.mu.Unlock()
		rest = max(lookEvery, (lookPart-1)*time.Since(now))
		for _, one := range cut {
			one.letGo()
		}
	}
}

// admit has the writes that wait go on, the first to come first: those whose
// readers take what they have, for as long as there is room, and the others
// where a quarter of it is free, which is for the first. One that can go on no
// more ends. room.mu is held.
func (room *room) admit(now time.Time) {
	room.queue = slices.DeleteFunc(room.queue, func(wait *waiter) bool {
		one, most := wait.of, room.most.Load()
		if err := one.over(now); err != nil {
			wait.done <- err
			return true
		}
		if one.taken.Load() == wait.taken {
			most = most / 4 * 3
		}
		if !one.nothing() && room.held.Load()+wait.need > most {
			return false
		}
		one.counted.Add(wait.need)
		room.held.Add(wait.need)
		wait.done <- nil
		return true
	})
}

// quiet is what the connections whose readers took nothing for so long hold.
// room.mu is held.
func (room *room) quiet(now time.Time, long time.Duration) (held int64) {
	for one := range room.conns {
		if one.still(now, long) && !one.stays() {
			held += one.counted.Load()
		}
	}
	return held
}

// unread are the connections whose readers took nothing for so long, the
// longest first, as many as hold that much over. room.mu is held.
func (room *room) unread(now time.Time, long time.Duration, over int64) (cut []*conn) {
	for one := range room.conns {
		if one.counted.Load() > 0 && one.still(now, long) && !one.stays() {
			cut = append(cut, one)
		}
	}
	slices.SortFunc(cut, func(one, other *conn) int { return cmp.Compare(one.since.Load(), other.since.Load()) })
	for at, one := range cut {
		if over <= 0 {
			return cut[:at]
		}
		over -= one.counted.Load()
	}
	return cut
}

// errLetGo is a connection let go of as its reader took none of what waited.
var errLetGo = errors.New("sendroom: the connection's reader took nothing for a while, and there was no more room")
