package approoms

import (
	"slices"
	"sync"
	"time"
)

// What rooms send the server, for apps whose worker answers each message
// rather than reading them in a loop. Messages come as fast as everyone in
// an app's rooms sends them and are answered as fast as the app's worker
// runs, so those that can't be answered yet wait in the app's line: a room's
// messages in the order they came, the app's rooms taking turns, and as many
// answered at once as the app has places for its calls. The line ends — at
// so many messages for a room and so many bytes for the app — and past it
// the newest message of the room with the most waiting goes, as a room's
// loop loses its newest (LoopQueue): one who floods a room takes no other
// room's turn, and what waits never outgrows the server's memory. A message
// that waited out its time goes too: an answer long after it is no answer.

const (
	// InboxBytes is the most one app's waiting messages hold together.
	InboxBytes = 16 << 20
	// waitingOverhead is what a message holds besides its text.
	waitingOverhead = 512
	// inboxTold is how often what an app's line let go is told of.
	inboxTold = time.Minute
)

// Waiting is a message as it waits: the app and the room it is for, the
// bytes of its text, whether it waited out its time, and what answers it.
type Waiting struct {
	App, Room string
	Bytes     int
	Over      func() bool
	// Answer runs the app for the message and returns once it is answered,
	// a panic in it logged rather than let out.
	Answer func()
}

// Inbox is the lines of the messages rooms sent the server, one for each app.
type Inbox struct {
	atOnce int
	lost   func(app string, messages int)

	mu    sync.Mutex
	lines map[string]*inboxLine
}

// inboxLine is one app's: its rooms with messages waiting, in the order of
// their turns, the bytes of them all, how many are being answered now, and
// how many the line let go that are still to tell of.
type inboxLine struct {
	rooms   map[string]*waitingRoom
	turns   []string
	bytes   int
	answers int
	lost    int
	telling bool
}

type waitingRoom struct {
	messages []Waiting
	bytes    int
}

// NewInbox makes the lines of a kind of app that answers atOnce messages at
// once; lost hears how many messages an app's line let go in a minute.
func NewInbox(atOnce int, lost func(app string, messages int)) *Inbox {
	return &Inbox{atOnce: atOnce, lost: lost, lines: map[string]*inboxLine{}}
}

// Take puts a message in its app's line, to be answered in its turn. It
// returns at once: a room hands its messages over as it reads them.
func (inbox *Inbox) Take(message Waiting) {
	message.Bytes += waitingOverhead
	inbox.mu.Lock()
	defer inbox.mu.Unlock()
	line := inbox.lines[message.App]
	if line == nil {
		line = &inboxLine{rooms: map[string]*waitingRoom{}}
		inbox.lines[message.App] = line
	}
	room := line.rooms[message.Room]
	if room == nil {
		room = &waitingRoom{}
		line.rooms[message.Room] = room
		line.turns = append(line.turns, message.Room)
	}
	room.messages = append(room.messages, message)
	room.bytes, line.bytes = room.bytes+message.Bytes, line.bytes+message.Bytes
	if len(room.messages) > LoopQueue {
		line.dropNewest(message.Room)
		inbox.tellLater(message.App, line)
	}
	for line.bytes > InboxBytes {
		line.dropNewest(line.fullest())
		inbox.tellLater(message.App, line)
	}
	if line.answers < inbox.atOnce && len(line.turns) > 0 {
		line.answers++
		go inbox.answer(message.App, line)
	}
}

// answer answers an app's messages one after another until none waits.
func (inbox *Inbox) answer(app string, line *inboxLine) {
	for {
		inbox.mu.Lock()
		message, waits := line.next()
		if !waits {
			line.answers--
			inbox.letGo(app, line)
			inbox.mu.Unlock()
			return
		}
		inbox.mu.Unlock()
		if message.Over() {
			inbox.mu.Lock()
			line.lost++
			inbox.tellLater(app, line)
			inbox.mu.Unlock()
			continue
		}
		message.Answer()
	}
}

// letGo lets an app's line go once nothing of it waits, is being answered or
// is still to tell of. The caller holds the lock.
func (inbox *Inbox) letGo(app string, line *inboxLine) {
	if line.answers == 0 && len(line.turns) == 0 && !line.telling {
		delete(inbox.lines, app)
	}
}

// tellLater tells how many messages the line let go, a minute's at once. The
// caller holds the lock.
func (inbox *Inbox) tellLater(app string, line *inboxLine) {
	if line.telling {
		return
	}
	line.telling = true
	time.AfterFunc(inboxTold, func() {
		inbox.mu.Lock()
		lost := line.lost
		line.lost, line.telling = 0, false
		inbox.letGo(app, line)
		inbox.mu.Unlock()
		inbox.lost(app, lost)
	})
}

// next takes the first message of the room whose turn it is.
func (line *inboxLine) next() (Waiting, bool) {
	if len(line.turns) == 0 {
		return Waiting{}, false
	}
	name := line.turns[0]
	line.turns = line.turns[1:]
	room := line.rooms[name]
	message := room.messages[0]
	room.messages[0] = Waiting{}
	room.messages = room.messages[1:]
	room.bytes, line.bytes = room.bytes-message.Bytes, line.bytes-message.Bytes
	if len(room.messages) == 0 {
		delete(line.rooms, name)
	} else {
		line.turns = append(line.turns, name)
	}
	return message, true
}

// fullest is the room with the most bytes waiting.
func (line *inboxLine) fullest() string {
	fullest, most := "", -1
	for name, room := range line.rooms {
		if room.bytes > most {
			fullest, most = name, room.bytes
		}
	}
	return fullest
}

// dropNewest lets a room's newest message go.
func (line *inboxLine) dropNewest(name string) {
	room := line.rooms[name]
	last := len(room.messages) - 1
	dropped := room.messages[last]
	room.messages[last] = Waiting{}
	room.messages = room.messages[:last]
	room.bytes, line.bytes = room.bytes-dropped.Bytes, line.bytes-dropped.Bytes
	line.lost++
	if last == 0 {
		delete(line.rooms, name)
		line.turns = slices.DeleteFunc(line.turns, func(turn string) bool { return turn == name })
	}
}
