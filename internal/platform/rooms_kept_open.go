package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/reearth/ygo/crdt"

	"leafen.org/leafen/internal/approoms"
)

// A kept room's document read as its first person comes, and whether they may
// come in to it.

var (
	// errRoomHeld is a room let go of or taken back to a copy right now.
	errRoomHeld = errors.New("the room is being changed")
	// errKeptFull is one more room than an app keeps.
	errKeptFull = fmt.Errorf("the app keeps as many rooms as it may (%d)", keptRoomsMost)
	// errKeptHeavy is one more large document than the server has the memory to have open.
	errKeptHeavy = errors.New("the server has as many large rooms open as its memory allows: try again once one empties")
)

// roomFor says whether a document of size stored bytes may open beside those
// open now; one alone always may.
func (kept *keptRooms) roomFor(size int64) bool {
	most, open := kept.openMost.Load(), int64(0)
	kept.mu.Lock()
	defer kept.mu.Unlock()
	for _, room := range kept.rooms {
		room.mu.Lock()
		if room.opens > 0 {
			open += room.sizeLocked()
		}
		room.mu.Unlock()
	}
	return most == 0 || open == 0 || open+size <= most
}

func (room *keptRoom) someoneIn() bool {
	if room == nil {
		return false
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	return room.opens > 0
}

// ready has a kept room's document there for someone to come in to, and answers which it is.
func (kept *keptRooms) ready(ctx context.Context, app *installed, room string) (life string, err error) {
	name := approoms.Name(app.manifest.ID, "", room)
	kept.mu.Lock()
	held := kept.held[name]
	kept.mu.Unlock()
	if held {
		return "", errRoomHeld
	}
	// Data that came back from a backup and isn't settled yet has its documents' names from before (settleRooms).
	if app.data == nil || app.data.unsettled.Load() {
		return "", errDataClosed
	}
	ctx, cancel := context.WithTimeout(ctx, appCallWait)
	defer cancel()
	open := kept.open(name).someoneIn()
	err = app.data.keeping(ctx, func(tx *sql.Tx) error {
		row, found, err := readKept(ctx, tx, room)
		if err != nil {
			return err
		}
		now := appNow().UnixMilli()
		if found {
			life = row.life
			if pieces := int64(0); !open {
				if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(piece)), 0) FROM _leafen_room_pieces WHERE room = ?`, room).Scan(&pieces); err != nil {
					return err
				}
				if !kept.roomFor(row.packedBytes + pieces) {
					return errKeptHeavy
				}
			}
			_, err := tx.ExecContext(ctx, `UPDATE _leafen_rooms SET seen = ? WHERE room = ?`, now, room)
			return err
		}
		count := 0
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM _leafen_rooms WHERE last > 0`).Scan(&count); err != nil {
			return err
		}
		if count >= keptRoomsMost {
			return errKeptFull
		}
		life = newLife()
		_, err = tx.ExecContext(ctx, `INSERT INTO _leafen_rooms (room, life, made, changed, seen) VALUES (?, ?, ?, ?, ?)`, room, life, now, now, now)
		return err
	})
	return life, err
}

// enterLocked counts a document in to the room of a name. One let go of, or of
// the app's file before the app was installed again, takes nothing any more:
// a new one stands in its place, and what is still open of the one before is
// counted in it, as its Shut goes by the name.
func (kept *keptRooms) enterLocked(name string, made func() *keptRoom) *keptRoom {
	next, before := made(), kept.rooms[name]
	if before != nil {
		before.mu.Lock()
		defer before.mu.Unlock()
		if !before.dropped && before.data == next.data {
			before.opens++
			return before
		}
		next.opens = before.opens
	}
	next.opens++
	kept.rooms[name] = next
	return next
}

// Opened reads a room's document as its first person comes (approoms.Keeper).
func (kept *keptRooms) Opened(name string, grant approoms.Grant, doc *crdt.Doc) error {
	app := kept.service.appByID(grant.App)
	if app == nil || app.data == nil {
		return errDataClosed
	}
	area, keeps := roomFiles(app.manifest.Slug)
	if !keeps {
		return errors.New("the app has no place for its rooms' documents")
	}
	kept.mu.Lock()
	if kept.held[name] {
		kept.mu.Unlock()
		return errRoomHeld
	}
	room := kept.enterLocked(name, func() *keptRoom {
		return &keptRoom{kept: kept, name: name, room: grant.Room, data: app.data, area: area}
	})
	kept.mu.Unlock()
	err := room.read(grant, doc)
	if err != nil {
		if !errors.Is(err, errRoomRenewed) {
			panicLog.Error("leafen app room not opened: its kept document couldn't be read", "service", Name, "app", grant.App, "error", err)
		}
		// One that didn't open has no Shut to come.
		room.shut()
		kept.forget(room)
	}
	return err
}

// read brings what is written of the room, and what waits to be, into the
// document people are about to edit, and hears what changes it from then on.
func (room *keptRoom) read(grant approoms.Grant, doc *crdt.Doc) error {
	room.saving.Lock()
	defer room.saving.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), saveWait)
	defer cancel()
	row, found, parts, err := packedParts(ctx, room.data, room.area, room.room)
	if err != nil {
		return err
	}
	if !found || row.life != grant.Life {
		return errRoomRenewed
	}
	pieceBytes := int64(0)
	for _, part := range parts {
		pieceBytes += int64(len(part))
	}
	if row.packed != "" {
		pieceBytes -= int64(len(parts[0]))
	}
	room.mu.Lock()
	if room.life != row.life {
		// What waited was changed in the document before this one.
		room.waiting, room.waitingBytes = nil, 0
	}
	parts = append(parts, room.waiting...)
	room.life, room.packedBytes, room.pieceBytes, room.pieces = row.life, row.packedBytes, pieceBytes, int(row.last-row.packedTo)
	room.full = room.sizeLocked() >= keptDocBytes
	room.mu.Unlock()
	if len(parts) > 0 {
		merged, err := crdt.MergeUpdatesV1(parts...)
		if err == nil {
			err = crdt.ApplyUpdateV1(doc, merged, nil)
		}
		if err != nil {
			return err
		}
	}
	doc.OnUpdate(func(update []byte, _ any) { room.heard(row.life, update) })
	return nil
}
