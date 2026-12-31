package servedfiles

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
)

// A drawing goes out as its cleaned drawing (CleanDrawing), read and written
// again whole, up to MaxDrawing of either. Made for each who asks, and held
// till they have it all, those of eighty who read none of a large one took
// four gigabytes. So all who are given the same drawing at once are given one
// cleaned of it, a large one is cleaned in its turn, and there is an end to
// what the drawings together hold for those with no sign-in.

const (
	// drawingsMost is what the drawings held at once take together, past which
	// no other is held for someone with no sign-in.
	drawingsMost = 192 << 20
	// drawingsAtOnce is how many large ones are read and cleaned at once, for
	// those with no sign-in and for everyone else apart, and smallDrawing how
	// large one is that waits for no turn.
	drawingsAtOnce = 2
	smallDrawing   = 256 << 10
)

// ErrNoRoom is a drawing there is no room to hold now (RefuseBusy).
var ErrNoRoom = errors.New("servedfiles: the drawings on their way take all the room there is for them")

// drawing is the cleaned drawing of some bytes, while anyone is given it.
type drawing struct {
	of [sha256.Size]byte
	// ready closes once it is cleaned, cleaned nil for bytes that clean to none.
	ready   chan struct{}
	cleaned []byte
	// Kept by readers.mu: how many hold it, and the room it is counted at.
	holds, room int
}

// The turns large drawings are cleaned in: those with no sign-in have their
// own, so that however many they ask for, no one who signed in waits for them.
var strangersTurns, turns = make(chan struct{}, drawingsAtOnce), make(chan struct{}, drawingsAtOnce)

// CleanedDrawing is the cleaned drawing of a stored SVG, to be read until done
// is called; cleaned is nil for a file that has none, which goes as it is, to
// save (Saved). The response is the one Hold gave.
func CleanedDrawing(ctx context.Context, response http.ResponseWriter, content io.Reader) (cleaned io.ReadSeeker, done func(), err error) {
	one, err := drawingOf(ctx, response, content)
	if one == nil || err != nil {
		return nil, func() {}, err
	}
	done = func() { readers.release(response, one) }
	select {
	case <-one.ready:
	case <-ctx.Done():
		done()
		return nil, func() {}, ctx.Err()
	}
	if one.cleaned == nil {
		done()
		return nil, func() {}, nil
	}
	return bytes.NewReader(one.cleaned), done, nil
}

// drawingOf holds the drawing of a file's bytes, cleaned now or for someone
// before; nil for a file too large to have one.
func drawingOf(ctx context.Context, response http.ResponseWriter, content io.Reader) (*drawing, error) {
	data, err := io.ReadAll(io.LimitReader(content, smallDrawing+1))
	if err != nil {
		return nil, err
	}
	if len(data) > smallDrawing {
		turn := turns
		if _, counted := response.(*readerResponse); counted {
			turn = strangersTurns
		}
		select {
		case turn <- struct{}{}:
			defer func() { <-turn }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		var whole bytes.Buffer
		whole.Write(data)
		if _, err := whole.ReadFrom(io.LimitReader(content, int64(MaxDrawing+1-len(data)))); err != nil {
			return nil, err
		}
		if data = whole.Bytes(); len(data) > MaxDrawing {
			return nil, nil
		}
	}
	one, made, err := readers.draw(response, sha256.Sum256(data), len(data))
	if err != nil || !made {
		return one, err
	}
	defer close(one.ready)
	if cleaned, err := CleanDrawing(data); err == nil {
		one.cleaned = bytes.Clone(cleaned)
	}
	readers.drawn(one, len(one.cleaned))
	return one, nil
}

// draw holds the drawing of some bytes for the reader a response is to; made
// is one that no one holds yet, for the caller to clean.
func (all *reading) draw(response http.ResponseWriter, of [sha256.Size]byte, room int) (one *drawing, made bool, err error) {
	all.mu.Lock()
	defer all.mu.Unlock()
	to, counted := response.(*readerResponse)
	if one = all.drawings[of]; one == nil {
		for counted && all.room+room > drawingsMost {
			if !all.letGo(func(each *reader) bool { return each.drawing != nil }) {
				return nil, false, ErrNoRoom
			}
		}
		one, made = &drawing{of: of, ready: make(chan struct{}), room: room}, true
		all.drawings[of] = one
		all.room += room
	}
	one.holds++
	if counted {
		to.reader.drawing = one
	}
	return one, made, nil
}

// drawn counts a drawing at what it takes once it is cleaned.
func (all *reading) drawn(one *drawing, room int) {
	all.mu.Lock()
	defer all.mu.Unlock()
	if all.drawings[one.of] == one {
		all.room += room - one.room
	}
	one.room = room
}

// release has the reader a response is to hold a drawing no more.
func (all *reading) release(response http.ResponseWriter, one *drawing) {
	all.mu.Lock()
	defer all.mu.Unlock()
	if to, counted := response.(*readerResponse); counted {
		// One let go of holds none already.
		if to.reader.drawing != one {
			return
		}
		to.reader.drawing = nil
	}
	all.undraw(one)
}

// undraw counts one fewer who hold a drawing; all.mu is held.
func (all *reading) undraw(one *drawing) {
	if one.holds--; one.holds == 0 {
		delete(all.drawings, one.of)
		all.room -= one.room
	}
}
