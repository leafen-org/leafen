package messenger

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// How much another server may have this one hold. Each thing asked has a
// size of its own, its answer too: what is said of one message is small,
// and only a page of a canvas, a list or a channel's history is large. And
// what all of them hold together has an end (federationRoom), counted by
// their bytes and by what those come to once read as JSON, which may be many
// times as much: past it one waits a moment, then is told to come another
// time. An answer holds its room for as long as it is used (usingAnswers),
// so that one server's large answers are few at a time however many ask.

// federationSize is the most a request and its answer hold, in bytes.
type federationSize struct{ asked, answered int64 }

// federationSizes are those of the requests that hold more than most do:
// what one person's call says whole (1 MB, its quotes written twice over),
// and the pages answered; and of those that hold less, a run told of.
var federationSizes = map[string]federationSize{
	"workflow.run":    {2 * mostToldRun, 64 << 10},
	"api.call":        {4 << 20, federationMost},
	"channel.history": {2 << 20, federationMost},
	"message.post":    {4 << 20, 4 << 20},
	"message.update":  {4 << 20, 4 << 20},
	"file.complete":   {4 << 20, 4 << 20},
}

// sizeOf is a request's, by what it asks.
func sizeOf(op string) federationSize {
	if one, ok := federationSizes[op]; ok {
		return one
	}
	return federationSize{2 << 20, 2 << 20}
}

// federationRoom is room for what servers send: so much in all, and so much
// of it one server's, the rest left for the others.
type federationRoom struct {
	most, each int64

	mu    sync.Mutex
	held  int64
	by    map[string]int64
	freed chan struct{}
}

// federationRooms are those a body goes through: room for it as it is read,
// and for what it comes to once read as JSON. Apart, what waits to be read
// so never keeps what is being read so from ending.
type federationRooms struct{ bodies, values federationRoom }

// openRooms sets how much there is, for the requests being answered here and
// for the answers being read: apart too, so one that waits for another
// server's answer is never waited for by it. All of it is a share of the
// memory the server plans for (account.Checks.Memory), at most what one
// planned for roomsPlanned has — about two fifths of that, a quarter of it
// for the answers once read —, and never less than the largest request or
// answer one server may send takes (2026-12-21: a 512 MiB server sized as a
// large one let one connected server hold 448 MiB of it).
func (w *web) openRooms() {
	planned := int64(roomsPlanned)
	if w.checks.Memory != nil {
		if memory := w.checks.Memory(); memory > 0 {
			planned = min(memory, planned)
		}
	}
	asked := largestAsked()
	w.requestsRooms.bodies.share(planned, 32<<20, 16<<20, asked)
	w.requestsRooms.values.share(planned, 192<<20, 96<<20, 3*asked)
	w.answersRooms.bodies.share(planned, 128<<20, 64<<20, federationMost)
	w.answersRooms.values.share(planned, 512<<20, 384<<20, 3*federationMost)
}

// roomsPlanned is the memory planned for from which the rooms are as large
// as they get.
const roomsPlanned = 2 << 30

// share sizes a room for a server planned for planned bytes, as large as
// most and each are for one planned for roomsPlanned and as much smaller as
// it is; one server's share is never under least, what its largest request
// or answer takes, and the whole never under that.
func (room *federationRoom) share(planned, most, each, least int64) {
	room.each = max(each*planned/roomsPlanned, least)
	room.most = max(most*planned/roomsPlanned, room.each)
}

// largestAsked is the most any request asks of the room, as it is read.
func largestAsked() int64 {
	largest := sizeOf("").asked
	for _, size := range federationSizes {
		largest = max(largest, size.asked)
	}
	return largest
}

// roomWait is how long one waits for room.
const roomWait = 10 * time.Second

// heldRoom is what one request or answer of a server's holds of a room.
type heldRoom struct {
	room *federationRoom
	by   string
	size int64
}

// more takes more room: errTooLarge for one that could never have it. One
// that holds none yet waits a moment for it; one that does, or that waited
// enough, has errTooMany, so none keeps another waiting while it waits.
func (held *heldRoom) more(ctx context.Context, size int64) error {
	room := held.room
	if held.size+size > room.each {
		return errTooLarge
	}
	var late <-chan time.Time
	for {
		room.mu.Lock()
		if room.held+size <= room.most && room.by[held.by]+size <= room.each {
			if room.by == nil {
				room.by = map[string]int64{}
			}
			room.held, room.by[held.by], held.size = room.held+size, room.by[held.by]+size, held.size+size
			room.mu.Unlock()
			return nil
		}
		if room.freed == nil {
			room.freed = make(chan struct{})
		}
		freed := room.freed
		room.mu.Unlock()
		if held.size > 0 {
			return errTooMany
		}
		if late == nil {
			timer := time.NewTimer(roomWait)
			defer timer.Stop()
			late = timer.C
		}
		select {
		case <-freed:
		case <-late:
			return errTooMany
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// letGo gives back all the room held, once what took it is done with.
func (held *heldRoom) letGo() {
	if held.size == 0 {
		return
	}
	room := held.room
	room.mu.Lock()
	defer room.mu.Unlock()
	room.held -= held.size
	if room.by[held.by] -= held.size; room.by[held.by] == 0 {
		delete(room.by, held.by)
	}
	held.size = 0
	if room.freed != nil {
		close(room.freed)
		room.freed = nil
	}
}

// less gives back some of the room held, what took it done with.
func (held *heldRoom) less(size int64) {
	if size = min(size, held.size); size <= 0 {
		return
	}
	room := held.room
	room.mu.Lock()
	defer room.mu.Unlock()
	room.held -= size
	if room.by[held.by] -= size; room.by[held.by] == 0 {
		delete(room.by, held.by)
	}
	held.size -= size
	if room.freed != nil {
		close(room.freed)
		room.freed = nil
	}
}

// answersInUse are the answers of other servers that something under way
// here asked for and uses — a request being answered, a copy's page being
// filled —: what they hold of the room stays held until it is done.
type answersInUse struct {
	mu   sync.Mutex
	held []*heldBody
	done bool
}

type answersInUseKey struct{}

// usingAnswers is ctx for something under way, whose answers of other
// servers keep their room until done is called.
func usingAnswers(ctx context.Context) (context.Context, func()) {
	answers := &answersInUse{}
	return context.WithValue(ctx, answersInUseKey{}, answers), answers.letGo
}

func (answers *answersInUse) keep(held *heldBody) bool {
	answers.mu.Lock()
	defer answers.mu.Unlock()
	if answers.done {
		return false
	}
	answers.held = append(answers.held, held)
	return true
}

func (answers *answersInUse) letGo() {
	answers.mu.Lock()
	held := answers.held
	answers.held, answers.done = nil, true
	answers.mu.Unlock()
	for _, one := range held {
		one.letGo()
	}
}

// keepAnswer has an answer read keep its room for as long as what ctx is
// for is under way: given back now where nothing is, or it is done.
func keepAnswer(ctx context.Context, held *heldBody) {
	if answers, ok := ctx.Value(answersInUseKey{}).(*answersInUse); ok && answers.keep(held) {
		return
	}
	held.letGo()
}

// heldBody is a body being read and worked on, and the room it holds.
type heldBody struct{ body, values heldRoom }

func (rooms *federationRooms) hold(server string) *heldBody {
	return &heldBody{body: heldRoom{room: &rooms.bodies, by: server}, values: heldRoom{room: &rooms.values, by: server}}
}

// as says whose body it is, once that is known.
func (held *heldBody) as(server string) { held.body.by, held.values.by = server, server }

func (held *heldBody) letGo() {
	held.body.letGo()
	held.values.letGo()
}

// read is a body of at most most bytes, read into as much as it is, so
// that what it holds is what is counted: where it says how long it is, its
// room is taken first and it is read into that; where it doesn't, it is
// read in pieces, each counted as it comes, then into one, the pieces given
// back after. (Read growing, as io.ReadAll reads, a body of 29 MB took five
// times as much before it was whole, none of it counted.)
func (held *heldBody) read(ctx context.Context, from io.Reader, says, most int64) ([]byte, error) {
	if says > most {
		return nil, errTooLarge
	}
	if says > 0 {
		if err := held.body.more(ctx, says); err != nil {
			return nil, err
		}
		body := make([]byte, says)
		if _, err := io.ReadFull(from, body); err != nil {
			return nil, err
		}
		return body, nil
	}
	pieces, size := [][]byte{}, int64(0)
	for piece := int64(pieceFirst); ; piece = min(2*piece, pieceMost) {
		piece = min(piece, most+1-size)
		if err := held.body.more(ctx, piece); err != nil {
			return nil, err
		}
		pieces = append(pieces, make([]byte, piece))
		read, err := io.ReadFull(from, pieces[len(pieces)-1])
		pieces[len(pieces)-1], size = pieces[len(pieces)-1][:read], size+int64(read)
		if size > most {
			return nil, errTooLarge
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if len(pieces) == 1 {
		return pieces[0], nil
	}
	if err := held.body.more(ctx, size); err != nil {
		return nil, err
	}
	body, given := make([]byte, 0, size), int64(0)
	for _, piece := range pieces {
		body, given = append(body, piece...), given+int64(cap(piece))
	}
	held.body.less(given)
	return body, nil
}

// pieceFirst and pieceMost are the sizes a body of no said length is read
// in: a small one in one, a large one in pieces of a few MB.
const (
	pieceFirst = 64 << 10
	pieceMost  = 4 << 20
)

// toDecode takes the room a JSON text takes as it is read: what Go
// allocates for its objects, lists and values, found by their signs alone
// (decodeObject …), and its words' bytes again, a sixteenth more for the
// sizes they are rounded up to. (Counted by what Go keeps of it once read,
// a page of 12 MB padded with small keys came to 88 MiB, and the heap grew
// by twice as much reading it; counted so, none of the kinds of text
// measured takes more than it is counted at.)
func (held *heldBody) toDecode(ctx context.Context, body []byte) error {
	return held.values.more(ctx, decodeCost(body))
}

// What Go 1.27 allocates (64-bit), with no collection meanwhile, reading
// JSON into maps, slices and values: an object, its map and the first group
// of its slots; each member past the first group's, the slots it takes as
// the map grows and those it grew past; a list, its slice; each element,
// its place and the places grown past — the slice doubles to 256 places,
// then grows by a quarter, leaving four times its size behind it —; each
// string, its header where it is a value, the rounding of a key's bytes.
const (
	decodeObject       = 340
	decodeMember       = 16
	decodeMemberGrown  = 176
	mapGroup           = 8
	decodeList         = 48
	decodeElement      = 48
	decodeElementGrown = 96
	sliceDoubling      = 256
	decodeString       = 16
)

// decodeCost is what reading body as JSON allocates, as toDecode counts it.
// Each object open counts its members up from 1, each list open down from
// -1.
func decodeCost(body []byte) int64 {
	size, quoted := int64(len(body))+int64(len(body))/16, false
	open := []int32{}
	for at := 0; at < len(body); at++ {
		switch sign := body[at]; {
		case quoted && sign == '\\':
			at++
		case sign == '"':
			if quoted = !quoted; quoted {
				size += decodeString
			}
		case quoted:
		case sign == '{':
			size, open = size+decodeObject, append(open, 1)
		case sign == '[':
			size, open = size+decodeList, append(open, -1)
		case sign == '}' || sign == ']':
			if len(open) > 0 {
				open = open[:len(open)-1]
			}
		case sign == ',' && len(open) > 0:
			switch top := &open[len(open)-1]; {
			case *top > 0:
				if *top++; *top > mapGroup {
					size += decodeMemberGrown
				} else {
					size += decodeMember
				}
			default:
				if *top--; *top < -sliceDoubling {
					size += decodeElementGrown
				} else {
					size += decodeElement
				}
			}
		}
	}
	return size
}
