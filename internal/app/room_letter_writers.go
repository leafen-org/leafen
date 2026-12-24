package app

import (
	"slices"
	"sync"
	"time"

	"github.com/reearth/ygo/crdt"
)

// Who sent the server which letter. The updates a page's room stores name whose
// connection each came through (attributedYgoUpdate), but one may hold a letter
// of another's as well: a letter that builds on one the room hasn't got waits
// in it, and goes in with the update that brings that one. Its page's history
// takes the update as its sender's; whether a letter may follow its line to a
// page its writer may not change (moved_line_typing.go) goes by who sent it,
// noted as it comes in and let go of once it is stored. A letter nobody is
// noted to have sent is nobody's: its own numbers say no more than what its
// sender wrote in them.
//
// A letter may wait in a room for as long as the room is open, so what is noted
// of it stays that long; the letters that waited go with the room, and what was
// noted a little later, as its last store may still be under way.

const (
	closedRoomLettersKept = 2 * time.Minute
	// A writer's letters are a run or two; one who sends them in more pieces
	// than this has the last alone noted.
	lettersSentRunsMost = 4096
)

type roomLetterWriters struct {
	mu    sync.Mutex
	rooms map[string]*roomLetters
}

type roomLetters struct {
	sent []lettersSent
	// closed is when the room closed; zero while it is open.
	closed time.Time
}

type lettersSent struct {
	writer ygoPersistenceActor
	ids    *crdt.IDSet
}

var lettersInRooms = roomLetterWriters{rooms: map[string]*roomLetters{}}

// took notes the letters of an update writer's connection sent, the first to
// send one its writer.
func (writers *roomLetterWriters) took(room string, writer ygoPersistenceActor, update []byte) {
	letters, err := crdt.ContentIDsFromUpdateV1(update)
	if err != nil || letters.Inserts.IsEmpty() {
		return
	}
	writers.mu.Lock()
	defer writers.mu.Unlock()
	held := writers.rooms[room]
	if held == nil {
		held = &roomLetters{}
		writers.rooms[room] = held
	}
	held.closed = time.Time{}
	fresh, own := letters.Inserts, -1
	for index, sent := range held.sent {
		if sent.writer == writer {
			own = index
		} else {
			fresh = crdt.ExcludeIDSet(fresh, sent.ids)
		}
	}
	switch {
	case fresh.IsEmpty():
	case own < 0:
		held.sent = append(held.sent, lettersSent{writer: writer, ids: fresh})
	default:
		if together := crdt.MergeIDSets(held.sent[own].ids, fresh); idRuns(together) <= lettersSentRunsMost {
			fresh = together
		}
		held.sent[own].ids = fresh
	}
}

func idRuns(ids *crdt.IDSet) int {
	runs := 0
	for _, client := range ids.Clients() {
		runs += len(ids.Ranges(client))
	}
	return runs
}

// closed has a room's letters go a while after it closed, and those of rooms
// that closed before.
func (writers *roomLetterWriters) closed(room string) {
	writers.mu.Lock()
	defer writers.mu.Unlock()
	now := time.Now()
	if held := writers.rooms[room]; held != nil {
		held.closed = now
	}
	for name, held := range writers.rooms {
		if !held.closed.IsZero() && now.Sub(held.closed) > closedRoomLettersKept {
			delete(writers.rooms, name)
		}
	}
}

// of is who sent the letters of a room not stored yet, as took noted them: a
// copy, as a set of IDs is put in order as it is read.
func (writers *roomLetterWriters) of(room string) []lettersSent {
	writers.mu.Lock()
	defer writers.mu.Unlock()
	held := writers.rooms[room]
	if held == nil {
		return nil
	}
	sent := slices.Clone(held.sent)
	for index := range sent {
		sent[index].ids = sent[index].ids.Clone()
	}
	return sent
}

// sayWhole marks the updates whose every letter their own writer sent. One kept
// past the room — as the server stopped, or its database was busy — is stored
// when nothing noted here is left.
func (writers *roomLetterWriters) sayWhole(room string, updates []attributedYgoUpdate) {
	sent := writers.of(room)
	for index, update := range updates {
		if update.actorID == "" {
			continue
		}
		letters, err := crdt.ContentIDsFromUpdateV1(update.update)
		if err != nil {
			continue
		}
		others := letters.Inserts
		for _, noted := range sent {
			if noted.writer == (ygoPersistenceActor{ActorID: update.actorID, Connection: update.connection}) {
				others = crdt.ExcludeIDSet(others, noted.ids)
			}
		}
		updates[index].whole = others.IsEmpty()
	}
}

// stored lets go of the letters updates held, once they are stored.
func (writers *roomLetterWriters) stored(room string, updates []attributedYgoUpdate) {
	typed, err := readLettersOfUpdates(updates)
	if err != nil {
		return
	}
	writers.mu.Lock()
	defer writers.mu.Unlock()
	held := writers.rooms[room]
	if held == nil {
		return
	}
	for index := range held.sent {
		for _, letters := range typed {
			held.sent[index].ids = crdt.ExcludeIDSet(held.sent[index].ids, letters.Inserts)
		}
	}
	held.sent = slices.DeleteFunc(held.sent, func(sent lettersSent) bool { return sent.ids.IsEmpty() })
	if len(held.sent) == 0 {
		delete(writers.rooms, room)
	}
}
