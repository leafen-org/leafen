package app

import (
	"database/sql"
	"errors"
	"sort"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
)

// What a page's stored text holds, without the text: the next clock of each
// of its writers and what was deleted — the snapshot a device's copy of the
// page is compared with (collaboration_state_vector.go), as is what a block
// moved or copied waits for (page_text_stored.go). A device asks whether the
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
	snapshot                                 *crdt.Snapshot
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

// emptyYgoSnapshot is the snapshot of a document with nothing in it.
func emptyYgoSnapshot() (*crdt.Snapshot, error) {
	return crdt.DecodeSnapshot([]byte{0, 0})
}

// ygoUpdateSnapshot is what a stored update holds, as a snapshot: its
// writers' next clocks and its deletions, read without applying it.
func ygoUpdateSnapshot(update []byte) (*crdt.Snapshot, error) {
	if len(update) == 0 {
		return emptyYgoSnapshot()
	}
	vector, err := crdt.EncodeStateVectorFromUpdate(update)
	if err != nil {
		return nil, err
	}
	clocks, err := crdt.DecodeStateVectorV1(vector)
	if err != nil {
		return nil, err
	}
	// Against its own clocks an update keeps no structs — a 0, for no writers
	// — and every deletion; the deletions with the clocks after them are a
	// snapshot's bytes (the delete set, then the state vector).
	deletions, err := crdt.DiffUpdateV1(update, clocks)
	if err != nil {
		return nil, err
	}
	if len(deletions) == 0 || deletions[0] != 0 {
		return nil, errors.New(errorCodeYgoPersistence)
	}
	encoded := make([]byte, 0, len(deletions)-1+len(vector))
	encoded = append(append(encoded, deletions[1:]...), vector...)
	return crdt.DecodeSnapshot(encoded)
}

// foldYgoUpdateSnapshot adds what a stored update holds to a summary.
func foldYgoUpdateSnapshot(into *crdt.Snapshot, update []byte) error {
	part, err := ygoUpdateSnapshot(update)
	if err != nil {
		return err
	}
	for client, clock := range part.StateVector {
		if clock > into.StateVector[client] {
			into.StateVector[client] = clock
		}
	}
	into.DeleteSet.Merge(part.DeleteSet)
	return nil
}

type storedTextHead struct {
	Revision         int64 `db:"state_revision"`
	FormatVersion    int   `db:"format_version"`
	SnapshotSequence int64 `db:"snapshot_sequence"`
	NextSequence     int64 `db:"next_sequence"`
}

// withStoredTextSummary has use read the summary of what the room's stored
// text holds — empty when none is stored — while no other ask changes it.
func withStoredTextSummary(app core.App, room string, use func(*crdt.Snapshot) error) error {
	stream := ygoCollaborationStream
	var head storedTextHead
	err := app.DB().NewQuery(`
		SELECT [[stored]].[[revision]] AS [[state_revision]], [[format_version]],
			[[snapshot_sequence]], [[next_sequence]]
		FROM {{` + stream.head + `}} JOIN {{` + stream.states + `}} AS [[stored]] USING ([[room]])
		WHERE [[room]] = {:room}
	`).Bind(dbx.Params{"room": room}).One(&head)
	if errors.Is(err, sql.ErrNoRows) {
		empty, err := emptyYgoSnapshot()
		if err != nil {
			return err
		}
		return use(empty)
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
	current := entry.snapshot != nil && entry.revision == head.Revision &&
		entry.snapshotSequence == head.SnapshotSequence && entry.nextSequence <= head.NextSequence
	if current {
		if current, err = entry.follow(app, room, head.NextSequence); err != nil {
			entry.snapshot = nil
			return err
		}
	}
	// Made again from the stored parts, once more if they changed as they were read.
	for tries := 0; !current && tries < 2; tries++ {
		if current, err = entry.rebuild(app, room); err != nil {
			entry.snapshot = nil
			return err
		}
	}
	if !current {
		entry.snapshot = nil
		return errors.New(errorCodeYgoPersistence)
	}
	return use(entry.snapshot)
}

// rebuild makes the summary from the stored state and the updates after it;
// false when they changed as they were read.
func (entry *storedTextSummary) rebuild(app core.App, room string) (bool, error) {
	entry.snapshot = nil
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
	snapshot, err := ygoUpdateSnapshot(stored.State)
	if err != nil {
		return false, err
	}
	entry.revision, entry.snapshotSequence = stored.StateRevision, stored.SnapshotSequence
	entry.nextSequence, entry.lastCreated, entry.lastBytes = stored.SnapshotSequence+1, 0, 0
	entry.snapshot = snapshot
	current, err := entry.follow(app, room, stored.NextSequence)
	if err != nil || !current {
		entry.snapshot = nil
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
		if err := foldYgoUpdateSnapshot(entry.snapshot, row.Update); err != nil {
			return false, err
		}
		entry.nextSequence, entry.lastCreated, entry.lastBytes = row.Sequence+1, row.Created, row.Bytes
	}
	return true, nil
}

// encodeYgoStateVector writes a state vector as a document's is written
// (crdt.EncodeStateVectorV1): how many writers, then each writer and its next
// clock, the highest writer first, as Yjs writes one — the same bytes the
// stored document itself answers.
func encodeYgoStateVector(vector crdt.StateVector) []byte {
	clients := make([]crdt.ClientID, 0, len(vector))
	for client := range vector {
		clients = append(clients, client)
	}
	sort.Slice(clients, func(a, b int) bool { return clients[a] > clients[b] })
	encoder := encoding.NewEncoder()
	encoder.WriteVarUint(uint64(len(clients)))
	for _, client := range clients {
		encoder.WriteVarUint(uint64(client))
		encoder.WriteVarUint(vector[client])
	}
	return encoder.Bytes()
}

// storedTextSummaryHolds says whether the stored text holds all a copy's
// snapshot does: every writer's text up to its clock, and every deletion,
// which only the delete set knows.
func storedTextSummaryHolds(stored, held *crdt.Snapshot) bool {
	for client, clock := range held.StateVector {
		if stored.StateVector.Clock(client) < clock {
			return false
		}
	}
	// The copy's deletions as an update with no structs: a 0, for no writers,
	// then the delete set a snapshot's bytes begin with (its empty state
	// vector, one 0, ends them).
	encoded := crdt.EncodeSnapshot(&crdt.Snapshot{DeleteSet: held.DeleteSet})
	update := append([]byte{0}, encoded[:len(encoded)-1]...)
	contains, err := crdt.SnapshotContainsUpdateV1(stored, update)
	return err == nil && contains
}
