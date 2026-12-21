// Package huddle keeps who is in each of the messenger's huddles and how they
// stand, over websockets at the server's own address. LiveKit carries their
// sound and pictures (package media); where it doesn't reach someone in a
// huddle — behind a proxy that reads only HTTP, for one —, these lines carry
// them for everyone in it instead: whoever reaches the messenger reaches its
// huddles, with no port, address or certificate of their own to set up. A
// browser makes each frame then (WebCodecs); the server reads none of them
// and hands each to the others.
//
// A person has two lines: one for voices, one for pictures, so a picture
// held up on the way holds no word up. A picture comes in two sizes and each
// listener is handed, of each sender, the size they ask for and their line
// bears; what would come late is let go, and a whole picture asked for anew.
//
// A frame is 12 bytes and its data: what it is (the kinds below), whether it
// stands by itself (1), whose it is (the server's to say), how a picture is
// written (its codec and, above it, its colours; the browsers' to know), and
// when it was taken (Unix milliseconds, eight bytes, big end first).
package huddle

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/guard"
)

// What a frame is.
const (
	// Voice is a piece of sound; the rest are pictures, each kind a source
	// in a size.
	Voice       = 1
	CameraLarge = 2
	CameraSmall = 3
	ScreenLarge = 4
	ScreenSmall = 5
	// ScreenSound is the sound of what is shared, on the voices' line.
	ScreenSound = 6
	// Answer says how much of what was sent has come (by its sender's count
	// of bytes, in the time's place).
	Answer = 8
	// Ask asks a sender for a whole picture of a kind (the kind in the
	// second byte).
	Ask = 9
	// People says who is here and how they stand, as JSON after the twelve
	// bytes: sent to everyone as it changes.
	People = 10
	// Wants says, as JSON, which size of which picture a listener has a
	// place for: {"<who>:<kind of the large one>": 0, 1 or 2}.
	Wants = 11
	// State is how a person stands, as JSON: muted, video, screen, sticker.
	State = 12
	// Reaction is an emoji's name over a person for a moment.
	Reaction = 13
	// Fall says LiveKit doesn't reach someone here, so the huddle goes by
	// these lines from now on: said by them, and to everyone.
	Fall = 14
)

const head = 12

const (
	ticketLife = time.Minute
	// Grace is how long someone whose lines are cut stays in, for a line
	// that comes back.
	Grace = 15 * time.Second
	// Most is how many people a huddle takes, as Slack's on its paid plans.
	Most      = 50
	maxFrame  = 2 << 20
	writeWait = 10 * time.Second
	pingEvery = 20 * time.Second
)

// Relay is every huddle going on.
type Relay struct {
	mu      sync.Mutex
	rooms   map[string]*room
	tickets map[string]ticket
	// Left is told when someone is out: they left, or their lines were cut
	// for longer than Grace.
	Left func(huddle, person string)
	// MayStay says whether the sign-in a line was opened with still lets its
	// person in: asked every half minute, and as Asked wakes it.
	MayStay func(person account.Identity) bool
	// Asked is woken when a person's lines are to ask MayStay again at once,
	// until what it answers with is called; nil for never.
	Asked func(accountID string) (<-chan struct{}, func())
	// Fell is told when a huddle goes by its own lines from now on.
	Fell     func(huddle string)
	upgrader websocket.Upgrader
	grace    time.Duration
}

type ticket struct {
	huddle, person string
	who            account.Identity
	expires        time.Time
	// lines are those not opened with it yet.
	lines map[string]bool
}

type room struct {
	// came is how many have come in.
	came   int
	people map[string]*person
	// numbers are who a frame's third byte means.
	numbers map[byte]*person
	// own says the huddle's sound and pictures go by these lines.
	own bool
	// theme is the picture everyone sees behind its people (theme.go).
	theme string
}

type person struct {
	// came is when they came in, among all who did: their place on every
	// screen.
	came   int
	id     string
	number byte
	// device is the ticket their lines came by: joining again elsewhere
	// takes the old ones' place.
	device string
	state  json.RawMessage
	lines  map[string]*line
	gone   *time.Timer
}

// New makes a relay.
func New() *Relay {
	return &Relay{rooms: map[string]*room{}, tickets: map[string]ticket{}, grace: Grace,
		upgrader: websocket.Upgrader{ReadBufferSize: 32 << 10, WriteBufferSize: 32 << 10}}
}

// Join lets a person into a huddle, with a ticket their two lines open with;
// false when it is full.
func (relay *Relay) Join(huddle, id string, who account.Identity) (string, bool) {
	random := make([]byte, 24)
	_, _ = rand.Read(random)
	value := base64.RawURLEncoding.EncodeToString(random)
	relay.mu.Lock()
	defer relay.mu.Unlock()
	now := time.Now()
	for key, old := range relay.tickets {
		if now.After(old.expires) {
			delete(relay.tickets, key)
		}
	}
	in := relay.rooms[huddle]
	if in == nil {
		in = &room{people: map[string]*person{}, numbers: map[byte]*person{}}
		relay.rooms[huddle] = in
	}
	one := in.people[id]
	if one == nil {
		if len(in.people) >= Most {
			return "", false
		}
		number := byte(1)
		for in.numbers[number] != nil {
			number++
		}
		in.came++
		one = &person{id: id, came: in.came, number: number, lines: map[string]*line{}, state: json.RawMessage(`{"muted":true}`)}
		in.people[id], in.numbers[number] = one, one
	}
	for _, old := range one.lines {
		old.end()
	}
	one.lines, one.device = map[string]*line{}, value
	relay.waitFor(huddle, in, one)
	relay.tickets[value] = ticket{huddle: huddle, person: id, who: who, expires: now.Add(ticketLife), lines: map[string]bool{"voice": true, "picture": true}}
	return value, true
}

// waitFor counts someone out unless a line of theirs opens in time.
func (relay *Relay) waitFor(huddle string, in *room, one *person) {
	if one.gone != nil {
		one.gone.Stop()
	}
	device := one.device
	one.gone = guard.After(relay.grace, "huddle left", func() {
		relay.mu.Lock()
		cut := in.people[one.id] == one && one.device == device && len(one.lines) == 0
		relay.mu.Unlock()
		if cut {
			relay.Leave(huddle, one.id)
		}
	})
}

// Leave takes a person out of a huddle.
func (relay *Relay) Leave(huddle, id string) {
	relay.mu.Lock()
	in := relay.rooms[huddle]
	if in == nil || in.people[id] == nil {
		relay.mu.Unlock()
		return
	}
	one := in.people[id]
	if one.gone != nil {
		one.gone.Stop()
	}
	for _, each := range one.lines {
		each.end()
	}
	delete(in.people, id)
	delete(in.numbers, one.number)
	for key, left := range relay.tickets {
		if left.huddle == huddle && left.person == id {
			delete(relay.tickets, key)
		}
	}
	if len(in.people) == 0 {
		delete(relay.rooms, huddle)
	}
	relay.sayPeople(in)
	told := relay.Left
	relay.mu.Unlock()
	if told != nil {
		told(huddle, id)
	}
}

// Own says whether a huddle goes by its own lines.
func (relay *Relay) Own(huddle string) bool {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	in := relay.rooms[huddle]
	return in != nil && in.own
}

// fall has a huddle go by its own lines from now on.
func (relay *Relay) fall(huddle string, in *room) {
	relay.mu.Lock()
	already := in.own
	in.own = true
	for _, one := range in.people {
		if line := one.lines["voice"]; line != nil && !already {
			line.put(said(Fall, nil))
		}
	}
	told := relay.Fell
	relay.mu.Unlock()
	if told != nil && !already {
		told(huddle)
	}
}

// Here are the people in a huddle, as they came in.
func (relay *Relay) Here(huddle string) []string {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	ids := []string{}
	if in := relay.rooms[huddle]; in != nil {
		for _, one := range in.inOrder() {
			ids = append(ids, one.id)
		}
	}
	return ids
}

// inOrder are a room's people as they came in.
func (in *room) inOrder() []*person {
	return slices.SortedFunc(maps.Values(in.people), func(a, b *person) int { return a.came - b.came })
}

// sayPeople tells everyone in a huddle who is in it and how they stand; the
// relay's lock is held.
func (relay *Relay) sayPeople(in *room) {
	type here struct {
		Number byte            `json:"n"`
		ID     string          `json:"id"`
		State  json.RawMessage `json:"state"`
	}
	list := []here{}
	for _, one := range in.inOrder() {
		list = append(list, here{one.number, one.id, one.state})
	}
	body, err := json.Marshal(list)
	if err != nil {
		return
	}
	frame := said(People, body)
	for _, one := range in.people {
		if each := one.lines["voice"]; each != nil {
			each.put(frame)
		}
	}
}

func said(kind byte, body []byte) []byte {
	return append([]byte{kind, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, body...)
}

// ServeHTTP opens one of a person's lines: ?ticket= and part=voice or
// picture.
func (relay *Relay) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	value, part := request.URL.Query().Get("ticket"), request.URL.Query().Get("part")
	relay.mu.Lock()
	held, ok := relay.tickets[value]
	if ok && held.lines[part] && time.Now().Before(held.expires) {
		delete(held.lines, part)
	} else {
		ok = false
	}
	relay.mu.Unlock()
	if !ok || relay.MayStay != nil && !relay.MayStay(held.who) {
		http.Error(response, "invalid_auth", http.StatusUnauthorized)
		return
	}
	socket, err := relay.upgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	defer socket.Close()
	mine := newLine(socket)
	defer mine.end()
	relay.mu.Lock()
	in := relay.rooms[held.huddle]
	if in == nil || in.people[held.person] == nil || in.people[held.person].device != value {
		relay.mu.Unlock()
		return
	}
	one := in.people[held.person]
	one.lines[part] = mine
	if one.gone != nil {
		one.gone.Stop()
	}
	if part == "voice" {
		relay.sayPeople(in)
		if in.own {
			// They were let in before it fell.
			mine.put(said(Fall, nil))
		}
	} else {
		// Those already showing something send a whole picture for whoever
		// came.
		for _, other := range in.people {
			if each := other.lines["picture"]; each != nil && other != one {
				for kind := byte(CameraLarge); kind <= ScreenSmall; kind++ {
					each.ask(kind)
				}
			}
		}
	}
	relay.mu.Unlock()
	guard.Go("huddle connection written", func() {
		var asked <-chan struct{}
		if relay.Asked != nil {
			wake, leave := relay.Asked(held.who.UserID)
			defer leave()
			asked = wake
		}
		mine.write(func() bool { return relay.MayStay == nil || relay.MayStay(held.who) }, asked)
	})
	relay.read(held.huddle, in, one, part, mine)
	relay.mu.Lock()
	if one.lines[part] == mine {
		delete(one.lines, part)
		if in.people[one.id] == one && len(one.lines) == 0 {
			relay.waitFor(held.huddle, in, one)
		}
	}
	relay.mu.Unlock()
}

// read hands on what a person sends on a line until it closes.
func (relay *Relay) read(huddle string, in *room, one *person, part string, mine *line) {
	mine.socket.SetReadLimit(maxFrame)
	alive := func(string) error { return mine.socket.SetReadDeadline(time.Now().Add(3 * pingEvery)) }
	_ = alive("")
	mine.socket.SetPongHandler(alive)
	var got int64
	for {
		kind, frame, err := mine.socket.ReadMessage()
		if err != nil {
			return
		}
		_ = alive("")
		if kind != websocket.BinaryMessage || len(frame) < head {
			continue
		}
		frame[2] = one.number
		switch what := frame[0]; {
		case what == Voice || what == ScreenSound || what == Reaction && len(frame) <= head+100:
			if part == "voice" {
				relay.each(in, one, part, func(other *line) { other.put(frame) })
			}
		case what == State && len(frame) <= head+500 && json.Valid(frame[head:]):
			relay.mu.Lock()
			one.state = append(json.RawMessage{}, frame[head:]...)
			relay.sayPeople(in)
			relay.mu.Unlock()
		case what == Fall:
			relay.fall(huddle, in)
		case what == Wants && len(frame) <= head+8000:
			wants := map[string]byte{}
			if json.Unmarshal(frame[head:], &wants) == nil {
				mine.wanted(wants)
			}
		case what >= CameraLarge && what <= ScreenSmall && part == "picture":
			got += int64(len(frame))
			mine.answer(got)
			relay.each(in, one, part, func(other *line) {
				if other.picture(frame) {
					mine.ask(what)
				}
			})
		}
	}
}

// each is everyone else's line of a part.
func (relay *Relay) each(in *room, one *person, part string, do func(*line)) {
	relay.mu.Lock()
	others := make([]*line, 0, len(in.people))
	for _, other := range in.people {
		if other != one && other.lines[part] != nil {
			others = append(others, other.lines[part])
		}
	}
	relay.mu.Unlock()
	for _, other := range others {
		do(other)
	}
}
