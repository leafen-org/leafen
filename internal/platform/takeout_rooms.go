package platform

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/reearth/ygo/crdt"

	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/datafiles"
)

// The documents of an app's kept rooms (rooms_kept.go) in its bundle: each as
// the Yjs document it is, rooms/<room>.yjs — one update that a new document
// applies —, and as JSON for whoever only reads it, rooms/<room>.json, with
// rooms.csv saying which room each is. They are of the same moment as the rest:
// read from the copy of the app's file, with the bytes beside it that the copy
// names, which stay a day after a room has others (packedBeforeFor). Neither
// has what was deleted from the document, nor the copies kept of earlier days.

// takenRoom is a kept room of the copy.
type takenRoom struct {
	name    string
	size    int64
	made    time.Time
	changed time.Time
}

// roomsKept is how many kept rooms an app has something in, installed or
// removed, and how much their documents take.
func (service *Service) roomsKept(ctx context.Context, slug string) (count int, bytes int64) {
	// dropped read: what the bundle has in it says so once it is made
	_ = service.readingData(ctx, slug, func(file asksFile) error {
		if there, err := hasRooms(ctx, file); err != nil || !there {
			return err
		}
		rooms, err := roomsOfCopy(ctx, file)
		for _, room := range rooms {
			count, bytes = count+1, bytes+room.size
		}
		return err
	})
	return count, bytes
}

// roomsWritten writes what the app's open rooms took and hasn't been written
// yet, so that what people see in them now is in the copy.
func (service *Service) roomsWritten(appID string) {
	service.kept.mu.Lock()
	open := []*keptRoom{}
	for name, room := range service.kept.rooms {
		if strings.HasPrefix(name, approoms.Name(appID, "", "")) {
			open = append(open, room)
		}
	}
	service.kept.mu.Unlock()
	for _, room := range open {
		room.save(false)
	}
}

// putRooms puts the kept rooms' documents in, from the copy whole of the app's file.
func (work *takeoutWork) putRooms(ctx context.Context, whole string) error {
	db, err := datafiles.OpenDatabase("file:" + whole + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if has, err := hasRooms(ctx, db); err != nil || !has {
		return err
	}
	rooms, err := roomsOfCopy(ctx, db)
	if err != nil || len(rooms) == 0 {
		return err
	}
	for _, room := range rooms {
		work.held.total.Add(room.size)
	}
	files, taken := make([]string, len(rooms)), map[string]bool{}
	for at, room := range rooms {
		plain := strings.TrimSuffix(fileNameOf(room.name, ".yjs", taken), ".yjs")
		if err := work.putRoom(ctx, db, room, "rooms/"+plain); err != nil {
			if ctx.Err() != nil || errors.Is(err, errTakeoutDisk) || work.parts.broken() {
				return errors.Join(ctx.Err(), err)
			}
			work.missed = append(work.missed, "rooms/"+plain+".yjs")
			continue
		}
		files[at] = "rooms/" + plain + ".yjs"
		work.made.Rooms++
		work.did(room.size)
	}
	return work.parts.spooled("rooms.csv", func(out *csvOut) error {
		out.header("room", "path", "made_at", "changed_at")
		for at, room := range rooms {
			out.text(room.name)
			out.known(files[at])
			out.known(takenTime(room.made))
			out.known(takenTime(room.changed))
			if err := out.end(); err != nil {
				return err
			}
		}
		return nil
	})
}

// roomsOfCopy are the rooms with something in them.
func roomsOfCopy(ctx context.Context, db asksFile) ([]takenRoom, error) {
	rows, err := db.QueryContext(ctx, `SELECT room, packed_bytes + COALESCE((SELECT SUM(length(piece)) FROM _leafen_room_pieces AS pieces
		WHERE pieces.room = rooms.room AND pieces.number > rooms.packed_to), 0), made, changed FROM _leafen_rooms AS rooms WHERE last > 0 ORDER BY room`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rooms := []takenRoom{}
	for rows.Next() {
		room, made, changed := takenRoom{}, int64(0), int64(0)
		if err := rows.Scan(&room.name, &room.size, &made, &changed); err != nil {
			return nil, err
		}
		room.made, room.changed = time.UnixMilli(made), time.UnixMilli(changed)
		rooms = append(rooms, room)
	}
	return rooms, rows.Err()
}

// putRoom puts one room's document in, under a name without its ending.
func (work *takeoutWork) putRoom(ctx context.Context, db *sql.DB, room takenRoom, name string) error {
	parts, err := work.roomParts(ctx, db, room.name)
	if err != nil {
		return err
	}
	state, err := packedState(parts)
	if err != nil {
		return err
	}
	parts = nil
	doc := crdt.New()
	if err := crdt.ApplyUpdateV1(doc, state, nil); err != nil {
		return err
	}
	read, err := roomJSON(doc)
	doc.Destroy()
	if err != nil {
		return err
	}
	if err := work.parts.put(takeoutEntry{name: name + ".yjs", size: int64(len(state)), modified: room.changed}, bytes.NewReader(state)); err != nil {
		return err
	}
	return work.parts.put(takeoutEntry{name: name + ".json", size: int64(len(read)), modified: room.changed}, bytes.NewReader(read))
}

// roomParts are what a room's document is made of, as the copy has it.
func (work *takeoutWork) roomParts(ctx context.Context, db *sql.DB, room string) ([][]byte, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	row, found, err := readKept(ctx, tx, room)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, os.ErrNotExist
	}
	pieces, err := readPieces(ctx, tx, room, row)
	if err != nil || row.packed == "" {
		return pieces, err
	}
	area, held := roomFiles(work.taken.slug)
	if !held {
		return nil, os.ErrNotExist
	}
	packed, err := readStored(ctx, area, row.packed)
	return append([][]byte{packed}, pieces...), err
}

// roomJSON is a document as JSON: each of its parts by its name, a map as an
// object, an array as a list, a text as its letters and XML as it is written.
// What kind a part is the document doesn't say, so it is told from what is in it.
func roomJSON(doc *crdt.Doc) ([]byte, error) {
	parts := map[string]json.RawMessage{}
	for name, kind := range doc.RootKinds() {
		read, err := json.RawMessage(nil), error(nil)
		switch kind {
		case crdt.RootMap:
			read, err = doc.GetMap(name).ToJSON()
		case crdt.RootArray:
			read, err = doc.GetArray(name).ToJSON()
		case crdt.RootText:
			read, err = doc.GetText(name).ToJSON()
		case crdt.RootXML:
			read, err = json.Marshal(doc.GetXmlFragment(name).ToXML())
		}
		if err != nil {
			return nil, err
		}
		parts[name] = read
	}
	return json.MarshalIndent(parts, "", " ")
}
