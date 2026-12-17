package app

import (
	"database/sql"
	"errors"
	"maps"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
)

// What a page's stored text holds, without the text: the runs of clocks each
// of its writers wrote and what was deleted — what a device's copy of the
// page is compared with (collaboration_state_vector.go), as is what a block
// moved or copied waits for (page_text_stored.go). Runs, not each writer's
// last clock: an update can be stored without the one before it — a block
// change carries the words written with it, and what was typed before them
// may still be on the device, its room away — and told by the last clock
// alone, the server held it all: a device let go of the only copy of the
// first line, its second stored (2026-12-13). A device asks whether the
// server holds its copy's text each time someone writing in the page pauses
// (the web app's lib/roomTextHeld.ts), and every answer read the page's whole
// stored document and decoded it two or three times: on a page whose text is
// some MB, at each pause of everyone writing in it. The summary is kept for
// each room asked about lately and brought up to date with only the updates
// stored since, so an answer costs what was written since the last one. A
// stored document compacted or rewritten (its state's revision changes), or
// an update taken back out of it (ygo_corrupt_update_recovery.go), has the
// summary made again from the stored parts.

// storedTextSummaryRooms is how many rooms' summaries are kept: the ones asked
// about last. A summary is a few bytes for each writer and each run of
// deletions, far less than its text.
const storedTextSummaryRooms = 64

const storedTextSummariesStoreKey = "leafen.collaboration.storedTextSummaries"

type storedTextSummary struct {
	mu sync.Mutex
	// What the summary was made from: the stored state's revision and the
	// sequence it stands at, the updates after it up to next, and the last of
	// those by when it was stored and its size (an update taken out leaves
	// its sequence to the next one stored).
	revision, snapshotSequence, nextSequence int64
	lastCreated                              int64
	lastBytes                                int
	// What the stored text holds; nil until it is made.
	held *storedTextHeld
	// When it was last asked for, among the server's summaries.
	used uint64
}

type storedTextSummaries struct {
	mu    sync.Mutex
	rooms map[string]*storedTextSummary
	asks  uint64
}

func storedTextSummariesOf(app core.App) *storedTextSummaries {
	return app.Store().GetOrSet(storedTextSummariesStoreKey, func() any {
		return &storedTextSummaries{rooms: map[string]*storedTextSummary{}}
	}).(*storedTextSummaries)
}

// room is the room's summary, made empty when there is none; the one asked
// for longest ago goes when there are too many.
func (summaries *storedTextSummaries) room(room string) *storedTextSummary {
	summaries.mu.Lock()
	defer summaries.mu.Unlock()
	summaries.asks++
	entry := summaries.rooms[room]
	if entry == nil {
		if len(summaries.rooms) >= storedTextSummaryRooms {
			oldest := ""
			for name, other := range summaries.rooms {
				if oldest == "" || other.used < summaries.rooms[oldest].used {
					oldest = name
				}
			}
			delete(summaries.rooms, oldest)
		}
		entry = &storedTextSummary{}
		summaries.rooms[room] = entry
	}
	entry.used = summaries.asks
	return entry
}

// storedTextHeld is what a page's text holds, or a copy of it: the runs of
// clocks inserted by each writer, and those deleted.
type storedTextHeld struct{ crdt.ContentIDs }

func emptyStoredTextHeld() *storedTextHeld {
	return &storedTextHeld{crdt.ContentIDs{Inserts: crdt.NewIDSet(), Deletes: crdt.NewIDSet()}}
}

// textHeldByUpdate is what an update holds, read without applying it.
func textHeldByUpdate(update []byte) (*storedTextHeld, error) {
	held := emptyStoredTextHeld()
	if len(update) == 0 {
		return held, nil
	}
	ids, err := crdt.ContentIDsFromUpdateV1(update)
	if err != nil {
		return nil, err
	}
	held.ContentIDs = ids
	return held, nil
}

// textHeldBySnapshot is what the document a snapshot was taken of holds:
// every writer's clocks up to the one it is at, and the snapshot's deletions.
func textHeldBySnapshot(snapshot *crdt.Snapshot) (*storedTextHeld, error) {
	// The deletions as an update with no structs: a 0, for no writers, then
	// the delete set a snapshot's bytes begin with (its empty state vector,
	// one 0, ends them).
	encoded := crdt.EncodeSnapshot(&crdt.Snapshot{DeleteSet: snapshot.DeleteSet})
	held, err := textHeldByUpdate(append([]byte{0}, encoded[:len(encoded)-1]...))
	if err != nil {
		return nil, err
	}
	for client, clock := range snapshot.StateVector {
		held.Inserts.Add(client, 0, clock)
	}
	return held, nil
}

// add brings in what another holds.
func (held *storedTextHeld) add(other *storedTextHeld) {
	for _, part := range []struct{ into, from *crdt.IDSet }{{held.Inserts, other.Inserts}, {held.Deletes, other.Deletes}} {
		for _, client := range part.from.Clients() {
			for _, run := range part.from.Ranges(client) {
				part.into.Add(client, run.Clock, run.Len)
			}
		}
	}
}

// holds says whether it holds all another does: each run of its text, and
// every deletion.
func (held *storedTextHeld) holds(other *storedTextHeld) bool {
	return crdt.ExcludeIDSet(other.Inserts, held.Inserts).IsEmpty() &&
		crdt.ExcludeIDSet(other.Deletes, held.Deletes).IsEmpty()
}

// stateVector is the clock each writer's text reaches without a gap from its
// start, as the stored document itself answers: what is stored past a gap
// counts once the gap is filled.
func (held *storedTextHeld) stateVector() crdt.StateVector {
	vector := crdt.StateVector{}
	for _, client := range held.Inserts.Clients() {
		if first := held.Inserts.Ranges(client)[0]; first.Clock == 0 {
			vector[client] = first.Len
		}
	}
	return vector
}

type storedTextHead struct {
	Revision         int64 `db:"state_revision"`
	FormatVersion    int   `db:"format_version"`
	SnapshotSequence int64 `db:"snapshot_sequence"`
	NextSequence     int64 `db:"next_sequence"`
}

// withStoredTextSummary has use read the summary of what the room's stored
// text holds — empty when none is stored — while no other ask changes it.
func withStoredTextSummary(app core.App, room string, use func(*storedTextHeld) error) error {
	stream := ygoCollaborationStream
	var head storedTextHead
	err := app.DB().NewQuery(`
		SELECT [[stored]].[[revision]] AS [[state_revision]], [[format_version]],
			[[snapshot_sequence]], [[next_sequence]]
		FROM {{` + stream.head + `}} JOIN {{` + stream.states + `}} AS [[stored]] USING ([[room]])
		WHERE [[room]] = {:room}
	`).Bind(dbx.Params{"room": room}).One(&head)
	if errors.Is(err, sql.ErrNoRows) {
		return use(emptyStoredTextHeld())
	}
	if err != nil {
		return err
	}
	if head.FormatVersion != ygoDocumentFormatVersion {
		return errors.New(errorCodeYgoFormatCutoverFailed)
	}
	entry := storedTextSummariesOf(app).room(room)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	current := entry.held != nil && entry.revision == head.Revision &&
		entry.snapshotSequence == head.SnapshotSequence && entry.nextSequence <= head.NextSequence
	if current {
		if current, err = entry.follow(app, room, head.NextSequence); err != nil {
			entry.held = nil
			return err
		}
	}
	// Made again from the stored parts, once more if they changed as they were read.
	for tries := 0; !current && tries < 2; tries++ {
		if current, err = entry.rebuild(app, room); err != nil {
			entry.held = nil
			return err
		}
	}
	if !current {
		entry.held = nil
		return errors.New(errorCodeYgoPersistence)
	}
	return use(entry.held)
}

// rebuild makes the summary from the stored state and the updates after it;
// false when they changed as they were read.
func (entry *storedTextSummary) rebuild(app core.App, room string) (bool, error) {
	entry.held = nil
	stored, found, err := loadYgoStreamHead(app, ygoCollaborationStream, room)
	if err != nil {
		return false, err
	}
	if !found {
		// Gone since its head was read: the room's next ask finds it so.
		return false, nil
	}
	if stored.FormatVersion != ygoDocumentFormatVersion {
		return false, errors.New(errorCodeYgoFormatCutoverFailed)
	}
	held, err := textHeldByUpdate(stored.State)
	if err != nil {
		return false, err
	}
	entry.revision, entry.snapshotSequence = stored.StateRevision, stored.SnapshotSequence
	entry.nextSequence, entry.lastCreated, entry.lastBytes = stored.SnapshotSequence+1, 0, 0
	entry.held = held
	current, err := entry.follow(app, room, stored.NextSequence)
	if err != nil || !current {
		entry.held = nil
	}
	return current, err
}

// follow adds the updates stored after the summary up to next to it, reading
// the last one it took again to tell it is still there; false when they
// aren't the ones it stands on.
func (entry *storedTextSummary) follow(app core.App, room string, next int64) (bool, error) {
	from := entry.nextSequence
	checked := from-1 > entry.snapshotSequence
	if checked {
		from--
	}
	if from >= next {
		return from == next, nil
	}
	rows := []struct {
		Sequence int64  `db:"sequence"`
		Update   []byte `db:"update_blob"`
		Bytes    int    `db:"bytes"`
		Created  int64  `db:"created"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[sequence]], CASE WHEN [[sequence]] >= {:taken} THEN [[update_blob]] END AS [[update_blob]],
			[[bytes]], [[created]]
		FROM {{` + ygoCollaborationStream.updates + `}}
		WHERE [[room]] = {:room} AND [[sequence]] >= {:from} AND [[sequence]] < {:next}
		ORDER BY [[sequence]]
	`).Bind(dbx.Params{"room": room, "from": from, "next": next, "taken": entry.nextSequence}).All(&rows); err != nil {
		return false, err
	}
	if int64(len(rows)) != next-from {
		return false, nil
	}
	for index, row := range rows {
		if row.Sequence != from+int64(index) || row.Bytes <= 0 {
			return false, nil
		}
		if checked && index == 0 {
			if row.Created != entry.lastCreated || row.Bytes != entry.lastBytes {
				return false, nil
			}
			continue
		}
		if row.Bytes != len(row.Update) {
			return false, nil
		}
		part, err := textHeldByUpdate(row.Update)
		if err != nil {
			return false, err
		}
		entry.held.add(part)
		entry.nextSequence, entry.lastCreated, entry.lastBytes = row.Sequence+1, row.Created, row.Bytes
	}
	return true, nil
}

// encodeYgoStateVector writes a state vector as a document's is written
// (crdt.EncodeStateVectorV1): how many writers, then each writer and its next
// clock, the highest writer first, as Yjs writes one — the same bytes the
// stored document itself answers.
func encodeYgoStateVector(vector crdt.StateVector) []byte {
	clients := slices.Sorted(maps.Keys(vector))
	slices.Reverse(clients)
	encoder := encoding.NewEncoder()
	encoder.WriteVarUint(uint64(len(clients)))
	for _, client := range clients {
		encoder.WriteVarUint(uint64(client))
		encoder.WriteVarUint(vector[client])
	}
	return encoder.Bytes()
}
