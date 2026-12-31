package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reearth/ygo/crdt"

	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/storedfiles"
)

// Rooms whose document is kept (the manifest's realtime.keep): a whiteboard is
// there again as people come back to it, and after the server started again.
//
// What changes a document is taken into memory as the room takes it, and
// written to the app's file together a few seconds later: people's edits never
// wait for the disk, nor for the app's own SQL, which may hold its file for
// seconds. The room's screens are told whether everything the room took is
// written (keptState), and say it is saved only then. One that couldn't be
// written stays in memory and is tried again.
//
// Each document has a name of its own (life): taken back to a copy, let go of
// and made anew, or come back from a backup, it is another. A screen that
// comes back says which it knew, and one that knew another isn't let in with
// it, as it would bring back everything changed since (issueRoom).

const (
	// saveAfter is how long after the first edit not yet written they are
	// written together: with the write itself well inside five seconds.
	saveAfter = 3 * time.Second
	// saveAgain and saveAgainMost are the waits between tries at a write that failed.
	saveAgain     = 2 * time.Second
	saveAgainMost = 30 * time.Second
	// saveWait is how long a write waits for its turn at the app's data.
	saveWait = 30 * time.Second
	// keptDocBytes is the most a kept document holds, keptDocNear from where
	// its screens are told, and keptDocRoom how much must be free again before
	// a full one takes more.
	keptDocBytes = 10 << 20
	keptDocNear  = 8 << 20
	keptDocRoom  = 256 << 10
	// keptRoomsMost is how many rooms with something in them an app keeps.
	keptRoomsMost = 1000
	// emptyRoomFor is how long a room nothing was ever put in is remembered.
	emptyRoomFor = 24 * time.Hour
)

// keptRooms are the kept rooms that are open, or have something left to write.
type keptRooms struct {
	service *Service
	mu      sync.Mutex
	rooms   map[string]*keptRoom
	// held are rooms being let go of or taken back to a copy: no one comes in meanwhile.
	held map[string]bool
	// openMost is how many stored bytes the documents open at once come to at
	// most (plan), 0 where the server's memory isn't known.
	openMost atomic.Int64
}

// keptRoom is one of them.
type keptRoom struct {
	kept       *keptRooms
	name, room string
	data       *appData
	area       storedfiles.Area

	// saving is held while the room's document is read or written.
	saving sync.Mutex

	mu   sync.Mutex
	life string
	// opens is how many documents of the room are open: one while people are in
	// it, and two where someone comes as the last is let go of, whose Shut may
	// come after the new one's Opened. Counted before the new one is read, so a
	// room about to be used is never let go of: what is changed in one that
	// isn't among the kept rooms is taken by no one.
	opens int
	// waiting is what the room took that isn't written, and writing that some of it is being written.
	waiting      [][]byte
	waitingBytes int64
	writing      bool
	timer        *time.Timer
	failures     int
	// packedBytes and pieceBytes are how much of the document is written, as one and in pieces.
	packedBytes, pieceBytes int64
	pieces                  int
	full, dropped           bool

	// telling is held while the screens are told how it stands, told last.
	telling sync.Mutex
	told    keptState
}

func newKeptRooms(service *Service) *keptRooms {
	return &keptRooms{service: service, rooms: map[string]*keptRoom{}, held: map[string]bool{}}
}

// keeps says a room of the app's is kept: one only a pass opens, where the manifest has realtime.keep.
func (manifest Manifest) keeps(room string) bool {
	return approoms.Passed(room) && partOf(manifest.Realtime).Keep != ""
}

func (kept *keptRooms) open(name string) *keptRoom {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	return kept.rooms[name]
}

func (room *keptRoom) sizeLocked() int64 {
	return room.packedBytes + room.pieceBytes + room.waitingBytes
}

// heard takes what changed the document, to be written with what comes in the
// next moments. It runs as the document takes the change, and never waits.
// life is the document's it changed: what comes late to one before is not this one's.
func (room *keptRoom) heard(life string, update []byte) {
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.dropped || room.life != life || len(update) == 0 {
		return
	}
	room.waiting = append(room.waiting, update)
	room.waitingBytes += int64(len(update))
	if !room.full && room.sizeLocked() >= keptDocBytes {
		// As large as it may be as far as its parts go: written as one now, which says how large it is.
		room.full = true
		room.saveInLocked(0)
		return
	}
	if room.timer == nil {
		room.saveInLocked(saveAfter)
	}
}

func (room *keptRoom) saveInLocked(wait time.Duration) {
	if room.timer != nil {
		room.timer.Stop()
	}
	room.timer = time.AfterFunc(wait, func() {
		defer guardedExit("saving a kept room")
		if room.save(false) {
			room.kept.forget(room)
		}
	})
}

// save writes what waits, and answers whether that went. emptied says the
// last person left: what is little is then written as one.
func (room *keptRoom) save(emptied bool) bool {
	room.saving.Lock()
	defer room.saving.Unlock()
	room.mu.Lock()
	if room.timer != nil {
		room.timer.Stop()
		room.timer = nil
	}
	taken, bytes, life, dropped := room.waiting, room.waitingBytes, room.life, room.dropped
	room.waiting, room.waitingBytes, room.writing = nil, 0, len(taken) > 0 && !dropped
	room.mu.Unlock()
	if dropped {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*saveWait)
	defer cancel()
	written, err := int64(0), error(nil)
	if len(taken) > 0 {
		written, err = room.write(ctx, life, taken)
	}
	room.mu.Lock()
	room.writing = false
	switch {
	case errors.Is(err, errRoomRenewed):
		// Let go of, or made anew, meanwhile: what was changed in the one before goes with it.
		room.dropped = true
	case err != nil:
		room.waiting, room.waitingBytes = append(taken, room.waiting...), room.waitingBytes+bytes
		room.failures++
		room.saveInLocked(min(saveAgain<<min(room.failures-1, 5), saveAgainMost))
		if room.failures == 1 {
			panicLog.Error("leafen app room not saved: what was changed waits in memory and is tried again", "service", Name, "app", appOf(room.name), "error", err)
		}
	default:
		if room.failures > 0 {
			panicLog.Warn("leafen app room saved again", "service", Name, "app", appOf(room.name))
		}
		room.failures = 0
		if len(taken) > 0 {
			room.pieceBytes, room.pieces = room.pieceBytes+written, room.pieces+1
		}
		if len(room.waiting) > 0 && room.timer == nil {
			room.saveInLocked(saveAfter)
		}
	}
	// A server that stops writes what every room took, and makes none of it one: that waits for the next time.
	due := err == nil && !room.kept.service.openings.Now().Over() && room.packDueLocked(emptied)
	room.mu.Unlock()
	if due {
		room.pack(ctx)
	}
	room.tell(false)
	return err == nil || errors.Is(err, errRoomRenewed)
}

// write puts what was changed in the app's file as one piece. The first of
// another day has the document as the last day left it kept as a copy first.
func (room *keptRoom) write(ctx context.Context, life string, updates [][]byte) (int64, error) {
	piece, err := updates[0], error(nil)
	if len(updates) > 1 {
		if piece, err = crdt.MergeUpdatesV1(updates...); err != nil {
			return 0, err
		}
	}
	now, day := appNow(), ""
	if err := room.data.keeping(ctx, func(tx *sql.Tx) error {
		row, found, err := readKept(ctx, tx, room.room)
		if found && row.last > 0 && row.day != "" && row.day != dayOf(now) {
			day = row.day
		}
		return err
	}); err != nil {
		return 0, err
	}
	if day != "" {
		// A copy that can't be made holds back no one's edits: the day has none.
		if err := room.copyDay(ctx, day); err != nil && !errors.Is(err, errRoomRenewed) {
			panicLog.Warn("leafen app room has no copy of the day", "service", Name, "app", appOf(room.name), "error", err)
		}
	}
	return int64(len(piece)), room.data.keeping(ctx, func(tx *sql.Tx) error { return keepPiece(ctx, tx, room.room, life, piece, now) })
}

// copyDay keeps the document as it stands as the last of a day.
func (room *keptRoom) copyDay(ctx context.Context, day string) error {
	row, err := room.data.pack(ctx, room.area, room.room)
	if err != nil {
		return err
	}
	room.packed(row)
	return room.data.keeping(ctx, func(tx *sql.Tx) error { return keepCopy(ctx, tx, room.room, day, appNow()) })
}

func (room *keptRoom) packed(row keptRow) {
	room.mu.Lock()
	defer room.mu.Unlock()
	room.packedBytes, room.pieceBytes, room.pieces = row.packedBytes, 0, 0
}

// packDueLocked says whether the pieces are to be written as one now.
func (room *keptRoom) packDueLocked(emptied bool) bool {
	switch {
	case room.dropped || room.pieces == 0:
		return false
	case room.full, room.pieces >= packPiecesMost, room.pieceBytes >= packBytes, emptied && room.packedBytes < packSmall:
		return true
	}
	return (emptied || room.pieces >= packPieces) && room.pieceBytes*packShare >= room.packedBytes
}

// pack writes the document as one, and says how large it is then.
func (room *keptRoom) pack(ctx context.Context) {
	row, err := room.data.pack(ctx, room.area, room.room)
	if err != nil {
		// The pieces are there: the next one tries again.
		panicLog.Warn("leafen app room not packed", "service", Name, "app", appOf(room.name), "error", err)
		return
	}
	room.packed(row)
	room.mu.Lock()
	defer room.mu.Unlock()
	switch size := room.sizeLocked(); {
	case size >= keptDocBytes:
		room.full = true
	case size < keptDocBytes-keptDocRoom:
		room.full = false
	}
}

// Shut writes what is left as the last person leaves (approoms.Keeper).
func (kept *keptRooms) Shut(name string) {
	room := kept.open(name)
	if room == nil {
		return
	}
	if room.save(room.shut() == 0) {
		kept.forget(room)
	}
}

// shut counts one of the room's documents out, and answers how many are open still.
func (room *keptRoom) shut() int {
	room.mu.Lock()
	defer room.mu.Unlock()
	room.opens = max(room.opens-1, 0)
	return room.opens
}

// forget lets go of a room no one is in and nothing of waits to be written.
func (kept *keptRooms) forget(room *keptRoom) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.opens == 0 && (len(room.waiting) == 0 || room.dropped) && kept.rooms[room.name] == room {
		if room.timer != nil {
			room.timer.Stop()
		}
		delete(kept.rooms, room.name)
	}
}

// settle writes what the kept rooms of an app — or, with none named, of every
// one — have left, their screens cut off already, before the app's file closes.
func (kept *keptRooms) settle(appID string) {
	kept.mu.Lock()
	rooms := []*keptRoom{}
	for name, room := range kept.rooms {
		if appID == "" || strings.HasPrefix(name, approoms.Name(appID, "", "")) {
			rooms = append(rooms, room)
		}
	}
	kept.mu.Unlock()
	for _, room := range rooms {
		if room.save(true) {
			kept.forget(room)
		}
	}
}

// StoreTaken writes what the kept rooms took and have in memory, and what the
// webhooks refused, while both go on (app.Service's StoreTaken).
func (service *Service) StoreTaken(ctx context.Context) error {
	service.kept.mu.Lock()
	rooms := make([]*keptRoom, 0, len(service.kept.rooms))
	for _, room := range service.kept.rooms {
		rooms = append(rooms, room)
	}
	service.kept.mu.Unlock()
	left := 0
	for _, room := range rooms {
		if ctx.Err() != nil || !room.save(false) {
			left++
		}
	}
	if left > 0 {
		return fmt.Errorf("%d apps' rooms not written", left)
	}
	return service.hookRefusals.Keep()
}

// keptAnew closes an app's rooms as a version is installed that keeps them
// where the one before didn't, or no longer does, or otherwise: a room opened
// as the one is opened anew as the other. A loop goes on as the version it began
// as, so that no game in play is cut, which it doesn't where the next one is told
// other than it was (renewLoops), nor where the data took steps (version_runs.go),
// nor where it would reach less outside than it did, by its own version (losesOut).
func (service *Service) keptAnew(before, now *installed) {
	// What the version before has open outside that isn't open any more ends too.
	cutShut(now.manifest.ID)
	if before != nil && (before.whole.TakesStrangers() != now.whole.TakesStrangers() || before.losesOut(now)) {
		service.renewLoops(now.manifest.ID)
	}
	if before != nil && partOf(before.manifest.Realtime).Keep != partOf(now.manifest.Realtime).Keep {
		service.closeRooms(now.manifest.ID)
	}
}
