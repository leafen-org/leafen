package huddle

import (
	"encoding/binary"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// line is one websocket of a person's, with what waits to go out on it:
// words and voices first, pictures after them.
type line struct {
	socket *websocket.Conn
	mu     sync.Mutex
	wake   chan struct{}
	closed chan struct{}
	once   sync.Once
	// first goes out before the pictures; counted is the latest answer to
	// what this line's person sent, and asks the pictures wanted whole of
	// them.
	first    [][]byte
	pictures [][]byte
	waiting  int
	counted  int64
	asks     map[byte]bool
	// showing is, of each sender's source, what this line is handed.
	showing map[string]*shown
	wants   map[string]byte
	now     func() time.Time
}

// shown is one source of one sender on a line: the size handed on, whether a
// whole picture is waited for, and since when the line bears it.
type shown struct {
	kind  byte
	whole bool
	calm  time.Time
	// shy grows each time the large picture didn't fit: it is tried again
	// later and later.
	shy time.Duration
}

const (
	// late is how old a picture may be and still go out, and heavy how much
	// may wait.
	late  = 400 * time.Millisecond
	heavy = 600 << 10
	calm  = 8 * time.Second
	// voices is how many pieces of sound may wait: two seconds of one
	// person's.
	voices = 100
)

func newLine(socket *websocket.Conn) *line {
	return &line{socket: socket, wake: make(chan struct{}, 1), closed: make(chan struct{}), asks: map[byte]bool{}, showing: map[string]*shown{}, wants: map[string]byte{}, now: time.Now}
}

func (l *line) end() {
	l.once.Do(func() {
		close(l.closed)
		_ = l.socket.Close()
	})
}

func (l *line) poke() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// put has words or a voice go out; what is too late to hear is let go.
func (l *line) put(frame []byte) {
	l.mu.Lock()
	if len(l.first) > voices {
		kept := l.first[:0]
		for at, one := range l.first {
			if one[0] != Voice && one[0] != ScreenSound || at > len(l.first)/2 {
				kept = append(kept, one)
			}
		}
		l.first = kept
	}
	l.first = append(l.first, frame)
	l.mu.Unlock()
	l.poke()
}

// answer says how much of what its person sent has come.
func (l *line) answer(got int64) {
	l.mu.Lock()
	l.counted = got
	l.mu.Unlock()
	l.poke()
}

// ask wants a whole picture of a kind of its person.
func (l *line) ask(kind byte) {
	l.mu.Lock()
	l.asks[kind] = true
	l.mu.Unlock()
	l.poke()
}

// wanted says which size of which source the line's screen has a place for.
func (l *line) wanted(wants map[string]byte) {
	l.mu.Lock()
	l.wants = wants
	l.mu.Unlock()
}

// large is the larger size of a kind's source, small the smaller.
func large(kind byte) byte { return kind &^ 1 }
func small(kind byte) byte { return kind | 1 }

// picture puts a picture in line, or lets it go; it says whether a whole one
// of its kind is needed of its sender.
func (l *line) picture(frame []byte) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	kind, whole := frame[0], frame[1] == 1
	source := strconv.Itoa(int(frame[2])) + ":" + strconv.Itoa(int(large(kind)))
	want, told := l.wants[source]
	if told && want == 0 {
		return false
	}
	now := l.now()
	one := l.showing[source]
	if one == nil {
		one = &shown{kind: large(kind), whole: true, calm: now, shy: calm}
		l.showing[source] = one
	}
	if len(l.pictures) > 0 {
		oldest := time.UnixMilli(int64(binary.BigEndian.Uint64(l.pictures[0][4:head])))
		if now.Sub(oldest) > late || l.waiting > heavy {
			// The line doesn't bear it: what waits is let go, and the small
			// pictures go out from here on.
			l.pictures, l.waiting = nil, 0
			for _, each := range l.showing {
				if each.kind == large(each.kind) {
					each.shy = min(2*each.shy, time.Minute)
				}
				each.kind, each.whole, each.calm = small(each.kind), true, now
			}
		}
	}
	aim := one.kind
	switch {
	case told && want == 1:
		aim = small(kind)
	case one.kind == small(kind) && now.Sub(one.calm) > one.shy:
		aim = large(kind)
	case one.kind == large(kind) && now.Sub(one.calm) > time.Minute:
		one.shy = calm
	}
	if aim != one.kind {
		// The other size takes this one's place once a whole picture of it
		// comes; until then this one goes on.
		if kind != aim || !whole {
			if kind == aim {
				return true
			}
		} else {
			one.kind, one.whole, one.calm = aim, false, now
		}
	}
	if kind != one.kind {
		return false
	}
	if one.whole {
		if !whole {
			return true
		}
		one.whole = false
	}
	l.pictures = append(l.pictures, frame)
	l.waiting += len(frame)
	l.poke()
	return false
}

// next is what goes out now; nil when nothing waits.
func (l *line) next() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.first) > 0 {
		frame := l.first[0]
		l.first = l.first[1:]
		return frame
	}
	if len(l.asks) > 0 {
		kind := slices.Min(slices.Collect(maps.Keys(l.asks)))
		delete(l.asks, kind)
		return []byte{Ask, kind, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	}
	if l.counted > 0 {
		frame := make([]byte, head)
		frame[0] = Answer
		binary.BigEndian.PutUint64(frame[4:], uint64(l.counted))
		l.counted = 0
		return frame
	}
	if len(l.pictures) > 0 {
		frame := l.pictures[0]
		l.pictures = l.pictures[1:]
		l.waiting -= len(frame)
		return frame
	}
	return nil
}

// write sends what waits, until the line closes or its person may no longer
// stay.
func (l *line) write(mayStay func() bool, asked <-chan struct{}) {
	defer l.end()
	ping, check := time.NewTicker(pingEvery), time.NewTicker(30*time.Second)
	defer ping.Stop()
	defer check.Stop()
	for {
		if frame := l.next(); frame != nil {
			_ = l.socket.SetWriteDeadline(time.Now().Add(writeWait))
			if l.socket.WriteMessage(websocket.BinaryMessage, frame) != nil {
				return
			}
			continue
		}
		select {
		case <-l.wake:
		case <-ping.C:
			if l.socket.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)) != nil {
				return
			}
		case <-check.C:
			if !mayStay() {
				return
			}
		case <-asked:
			if !mayStay() {
				return
			}
		case <-l.closed:
			return
		}
	}
}
