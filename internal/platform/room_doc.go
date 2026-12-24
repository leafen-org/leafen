package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/reearth/ygo/crdt"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
)

// The document of a kept room as a worker has it (leafen_room_doc): its named
// parts as JSON, and values put in its maps. A worker that wants more of a
// document than its values — who wrote what, a text changed as people type in
// it — has a screen for that.

const (
	// maxRoomDocAnswer is how many bytes of a document one call reads, and
	// maxRoomDocSet how many it sets: what one screen may say at once.
	maxRoomDocAnswer = 4 << 20
	maxRoomDocSet    = 256 << 10
	// maxRoomDocName is how long the name of a part, or of a key in one, may be.
	maxRoomDocName = 200
)

// docWriters are under which number the server wrote last in each room's
// document, and how far: a document read anew goes on under it where it reaches
// exactly there, rather than gain a writer at every call. Any other — taken
// back to a copy, made anew, the server started again — has a new one.
type docWriters struct {
	mu   sync.Mutex
	last map[string]docWriter
}

type docWriter struct {
	client crdt.ClientID
	clock  uint64
}

// docWritersMost is how many rooms' are remembered.
const docWritersMost = 4096

// write has change write in a room's document, one at a time.
func (writers *docWriters) write(name string, doc *crdt.Doc, change func() error) error {
	writers.mu.Lock()
	defer writers.mu.Unlock()
	if last, wrote := writers.last[name]; wrote && doc.StateVector()[last.client] == last.clock {
		doc.SetClientID(last.client)
	}
	if err := change(); err != nil {
		return err
	}
	if writers.last == nil || len(writers.last) >= docWritersMost {
		writers.last = map[string]docWriter{}
	}
	client := doc.ClientID()
	writers.last[name] = docWriter{client: client, clock: doc.StateVector()[client]}
	return nil
}

// roomDocument is leafen_room_doc for a run. What it sets is written before
// it answers, and everyone in the room has it as an edit of anyone's; what it
// reads leaves the room as it was, and one no one made has nothing in it.
func (service *Service) roomDocument(run performance, reads bool) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, err := readRoomDoc(payload)
		if err != nil {
			return nil, err
		}
		if len(asked.Set) > 0 && reads {
			return nil, saysNo(reasonChanges, "The manifest says this action only reads (reads): it changes no room's document.")
		}
		var life string
		if len(asked.Set) > 0 {
			life, err = service.kept.ready(ctx, run.app, asked.Room)
		} else {
			life, err = service.kept.lifeOf(ctx, run.app, asked.Room)
		}
		if err != nil {
			return nil, docNo(ctx, err)
		}
		if life == "" {
			return docParts(crdt.New(), asked.Read)
		}
		answer := []byte("{}")
		grant := approoms.Grant{App: run.app.manifest.ID, Room: asked.Room, Kept: true, Life: life}
		name := approoms.Name(grant.App, "", grant.Room)
		var worked error
		if err := service.rooms.Document(ctx, grant, func(doc *crdt.Doc, change func(func(*crdt.Transaction))) {
			if len(asked.Read) > 0 {
				answer, worked = docParts(doc, asked.Read)
				return
			}
			worked = service.setInRoom(name, doc, change, asked.Set)
		}); err != nil {
			return nil, docNo(ctx, err)
		}
		if worked != nil {
			return nil, worked
		}
		// One no one is in was written as it was let go of.
		if room := service.kept.open(name); len(asked.Set) > 0 && room != nil && !room.save(false) {
			return nil, saysNo(reasonFailed, "The room has it, but it couldn't be written just now: it is tried again.")
		}
		return answer, nil
	}
}

// setInRoom puts values in an open room's document.
func (service *Service) setInRoom(name string, doc *crdt.Doc, change func(func(*crdt.Transaction)), sets []roomDocSet) error {
	room := service.kept.open(name)
	if room == nil {
		return saysNo(reasonBusy, "The room is being changed just now; try again.")
	}
	// A document that is full, or a disk that is, still has what is there taken away.
	adds := slices.ContainsFunc(sets, func(set roomDocSet) bool { return string(set.Value) != "null" })
	if state := room.state(); adds && !state.Takes {
		switch state.Why {
		case reasonDiskLow:
			return errDiskLow
		case reasonGone:
			return saysNo(reasonGone, "The room was let go of.")
		}
		return saysNo(reasonSize, "The room's document is as large as one may be, %d MB: take something away first.", keptDocBytes>>20)
	}
	return service.docWriters.write(name, doc, func() error { return docSets(doc, change, sets) })
}

// lifeOf is which document a kept room has, "" for a room there is none of.
func (kept *keptRooms) lifeOf(ctx context.Context, app *installed, room string) (life string, err error) {
	if app.data == nil || app.data.unsettled.Load() {
		return "", errDataClosed
	}
	ctx, cancel := context.WithTimeout(ctx, appCallWait)
	defer cancel()
	open := kept.open(approoms.Name(app.manifest.ID, "", room)).someoneIn()
	err = app.data.keeping(ctx, func(tx *sql.Tx) error {
		row, found, err := readKept(ctx, tx, room)
		if err != nil || !found {
			return err
		}
		pieces := int64(0)
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(length(piece)), 0) FROM _leafen_room_pieces WHERE room = ?`, room).Scan(&pieces); err != nil {
			return err
		}
		if !open && !kept.roomFor(row.packedBytes+pieces) {
			return errKeptHeavy
		}
		life = row.life
		return nil
	})
	return life, err
}

// docNo is a room's document that couldn't be had, as the worker is told it.
func docNo(ctx context.Context, err error) error {
	switch no := (*hostNo)(nil); {
	case errors.As(err, &no):
		return err
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, errKeptFull):
		return saysNo(reasonSize, "The app keeps as many rooms as it may, %d.", keptRoomsMost)
	case errors.Is(err, errKeptHeavy):
		return saysNo(reasonBusy, "The server has as many large rooms open as its memory allows; try again once one empties.")
	case errors.Is(err, errRoomHeld), errors.Is(err, errRoomRenewed), errors.Is(err, errDataClosed), errors.Is(err, context.DeadlineExceeded):
		return saysNo(reasonBusy, "The room is being changed just now; try again.")
	}
	panicLog.Error("leafen app room's document not had by its worker", "service", Name, "error", err)
	return saysNo(reasonFailed, "The room's document couldn't be read.")
}

// docParts are parts of a document, by the names and kinds asked for. A part
// nothing was put in yet reads as an empty one.
func docParts(doc *crdt.Doc, asked map[string]string) (answer []byte, err error) {
	defer func() { err = otherKind(recover(), err) }()
	parts, size := map[string]json.RawMessage{}, 0
	for name, kind := range asked {
		var part []byte
		var err error
		switch kind {
		case "map":
			part, err = doc.GetMap(name).ToJSON()
		case "array":
			part, err = doc.GetArray(name).ToJSON()
		case "text":
			part, err = doc.GetText(name).ToJSON()
		case "xml":
			part, err = json.Marshal(doc.GetXmlFragment(name).ToXML())
		}
		if err != nil {
			return nil, err
		}
		if size += len(part); size > maxRoomDocAnswer {
			return nil, saysNo(reasonSize, "One call reads at most %d MB of a document: ask for fewer of its parts.", maxRoomDocAnswer>>20)
		}
		parts[name] = part
	}
	return json.Marshal(parts)
}

// docSets puts values in a document's maps, all in one change that transact
// makes; a null takes the key away.
func docSets(doc *crdt.Doc, transact func(func(*crdt.Transaction)), sets []roomDocSet) (err error) {
	defer func() { err = otherKind(recover(), err) }()
	maps, values := map[string]*crdt.YMap{}, make([]any, len(sets))
	for index, set := range sets {
		if err := json.Unmarshal(set.Value, &values[index]); err != nil {
			return saysNo(reasonRequest, "The value for %q isn't JSON.", set.Key)
		}
		if maps[set.In] == nil {
			// Found before the change: a document is asked for its parts outside one.
			maps[set.In] = doc.GetMap(set.In)
		}
	}
	transact(func(change *crdt.Transaction) {
		for index, set := range sets {
			if values[index] == nil {
				maps[set.In].Delete(change, set.Key)
				continue
			}
			maps[set.In].Set(change, set.Key, values[index])
		}
	})
	return nil
}

// otherKind is the answer for a part asked for as another kind than it was
// before, which the document panics at; any other panic goes on.
func otherKind(recovered any, err error) error {
	if recovered == nil {
		return err
	}
	if of, is := recovered.(error); is && errors.Is(of, crdt.ErrRootTypeMismatch) {
		return saysNo(reasonRequest, "A part of the document is of another kind than was asked for.")
	}
	panic(recovered)
}
