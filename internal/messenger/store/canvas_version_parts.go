package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
)

// A canvas keeps a version for each minute it is edited in. Each kept whole
// would hold the whole canvas again, and a long canvas edited for an hour
// sixty times over; so a version keeps only what the canvas gained since
// the one before it, its part, and reads back as the parts put together
// from the last version kept whole. The newest version stays whole while it
// is the one each edit changes, and becomes a part once the next begins. A
// run of parts ends, the version kept whole again, once they would come to
// as much as the canvas itself: reading one takes no more than twice the
// canvas, and what the versions keep comes to about twice what was edited.

// stepCanvasVersionParts notes, on each version of a canvas, the version
// kept whole whose state its own adds to (base; none for one kept whole),
// and what of the shared document it holds (vector, its state vector), so
// the version after it may keep only what it gains.
const stepCanvasVersionParts = `
ALTER TABLE canvas_versions ADD COLUMN base INTEGER;
ALTER TABLE canvas_versions ADD COLUMN vector BLOB;
`

// mostParts is the longest run of parts after a version kept whole, so
// reading one puts no more than so many together.
const mostParts = 360

// keepPart has the version before the one beginning now — kept whole while
// it was the newest — keep only what it gained since the one before it,
// where those before it allow.
func (w *Writer) keepPart(file, version int64) error {
	var state, before []byte
	var base sql.NullInt64
	err := w.row(`SELECT v.state, p.vector, p.base FROM canvas_versions AS v JOIN canvas_versions AS p ON p.canvas = v.canvas AND p.version = v.version - 1
		WHERE v.canvas = ? AND v.version = ? AND v.base IS NULL`, file, version).Scan(&state, &before, &base)
	if errors.Is(err, sql.ErrNoRows) {
		// The first version, or none: it is kept whole, holding what it holds.
		return w.noteHeld(file, version)
	} else if err != nil {
		return err
	}
	held, err := heldVector(state)
	if err != nil {
		return err
	}
	vector := encodeVector(held)
	if before == nil {
		return w.keepWhole(file, version, vector)
	}
	earlier, err := crdt.DecodeStateVectorV1(before)
	if err != nil || !covers(held, earlier) {
		// What it holds isn't all the one before held and more: it stays
		// whole, beginning a run of its own.
		return w.keepWhole(file, version, vector)
	}
	part, err := crdt.DiffUpdateV1(state, earlier)
	if err != nil {
		return err
	}
	from := version - 1
	if base.Valid {
		from = base.Int64
	}
	var parts, bytes int64
	if err := w.row(`SELECT count(*), ifnull(sum(length(state)), 0) FROM canvas_versions WHERE canvas = ? AND version > ? AND version < ?`,
		file, from, version).Scan(&parts, &bytes); err != nil {
		return err
	}
	if parts >= mostParts || bytes+int64(len(part)) >= int64(len(state)) {
		return w.keepWhole(file, version, vector)
	}
	_, err = w.exec(`UPDATE canvas_versions SET state = ?, base = ?, vector = ? WHERE canvas = ? AND version = ?`, part, from, vector, file, version)
	return err
}

// noteHeld notes what a version kept whole holds, where it is there.
func (w *Writer) noteHeld(file, version int64) error {
	var state []byte
	err := w.row(`SELECT state FROM canvas_versions WHERE canvas = ? AND version = ? AND base IS NULL`, file, version).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	held, err := heldVector(state)
	if err != nil {
		return err
	}
	return w.keepWhole(file, version, encodeVector(held))
}

func (w *Writer) keepWhole(file, version int64, vector []byte) error {
	_, err := w.exec(`UPDATE canvas_versions SET vector = ? WHERE canvas = ? AND version = ?`, vector, file, version)
	return err
}

// heldVector is what of a shared document a state surely holds: each
// writer's edits from their first up to any gap — those after a gap wait
// for what comes before them.
func heldVector(state []byte) (crdt.StateVector, error) {
	ids, err := crdt.ContentIDsFromUpdateV1(state)
	if err != nil {
		return nil, err
	}
	held := crdt.StateVector{}
	for _, client := range ids.Inserts.Clients() {
		if ranges := ids.Inserts.Ranges(client); len(ranges) > 0 && ranges[0].Clock == 0 {
			held[client] = ranges[0].Len
		}
	}
	return held, nil
}

// covers says whether a state vector holds all another does.
func covers(vector, other crdt.StateVector) bool {
	for client, clock := range other {
		if vector.Clock(client) < clock {
			return false
		}
	}
	return true
}

// encodeVector writes a state vector as Yjs does, so crdt reads it back.
func encodeVector(vector crdt.StateVector) []byte {
	return encoding.EncodeBytes(func(enc *encoding.Encoder) {
		enc.WriteVarUint(uint64(len(vector)))
		for client, clock := range vector {
			enc.WriteVarUint(uint64(client))
			enc.WriteVarUint(clock)
		}
	})
}

// CanvasVersionState is a kept version's document: as it was kept, or the
// parts from the version kept whole before it put together.
func (store *Store) CanvasVersionState(ctx context.Context, file, version int64) ([]byte, error) {
	var state []byte
	var base sql.NullInt64
	err := store.db.QueryRowContext(ctx, `SELECT state, base FROM canvas_versions WHERE canvas = ? AND version = ?`, file, version).Scan(&state, &base)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil || !base.Valid {
		return state, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT state FROM canvas_versions WHERE canvas = ? AND version >= ? AND version < ? ORDER BY version`,
		file, base.Int64, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	parts := [][]byte{}
	for rows.Next() {
		var part []byte
		if err := rows.Scan(&part); err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return crdt.MergeUpdatesV1(append(parts, state)...)
}
