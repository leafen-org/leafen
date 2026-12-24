package platform

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/reearth/ygo/crdt"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"

	"leafen.org/leafen/internal/storedfiles"
)

// How a kept room's document is stored: what changed it, piece by piece, in
// the platform's own tables of the app's file (appdata_hidden_steps.go), and
// the document as it was last packed as bytes beside it, under a key those
// tables have (rooms_kept_files.go). The pieces go in one transaction each, so
// what was said to be saved is there however the server ends, and the file —
// which every backup copies whole — stays small.

const (
	// keptPieceMost is the most one piece holds in the file, where an app's own values end at maxValueBytes.
	keptPieceMost = 64 << 20
	// keptCopies is how many copies of a room's document are kept.
	keptCopies = 3
	// packedBeforeFor is how long the bytes of what was packed before stay: a
	// backup under way has the tables as they were.
	packedBeforeFor = 24 * time.Hour
	// A room's pieces are packed into its document once they are
	// packPieces and weigh a packShare of it, packBytes, or packPiecesMost
	// whatever it weighs, as a page's updates are: packed at every few, a
	// large document would be written whole again and again.
	packPieces     = 64
	packShare      = 8
	packBytes      = 1 << 20
	packPiecesMost = 1024
	// packSmall is a document written again for the few pieces left as its room empties.
	packSmall = 1 << 20
)

// keptRow is a kept room as the file has it.
type keptRow struct {
	life, packed          string
	packedBytes, packedTo int64
	last, changed         int64
	day                   string
}

// newLife names a room's document, a name of its own each time it is made.
func newLife() string {
	raw := make([]byte, 9)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// keeping changes the platform's own tables of the app's file in one
// transaction, in its turn among the app's calls.
func (data *appData) keeping(ctx context.Context, change func(tx *sql.Tx) error) error {
	return data.inOne(ctx, nil, change)
}

// looking reads them so, as they stood at one moment. It takes no turn to
// write as it begins, which the replica that follows the file may hold.
func (data *appData) looking(ctx context.Context, look func(tx *sql.Tx) error) error {
	return data.inOne(ctx, &sql.TxOptions{ReadOnly: true}, look)
}

func (data *appData) inOne(ctx context.Context, options *sql.TxOptions, work func(tx *sql.Tx) error) error {
	if err := data.take(ctx); err != nil {
		return err
	}
	defer data.give()
	// A piece may hold more than a value of the app's; none of the app's SQL runs meanwhile.
	if _, err := sqlite.Limit(data.conn, sqlitelib.SQLITE_LIMIT_LENGTH, keptPieceMost); err != nil {
		return err
	}
	defer func() { _, _ = sqlite.Limit(data.conn, sqlitelib.SQLITE_LIMIT_LENGTH, maxValueBytes) }()
	tx, err := data.conn.BeginTx(context.WithoutCancel(ctx), options)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// readKept is a room as the file has it, false for one it hasn't.
func readKept(ctx context.Context, tx *sql.Tx, room string) (keptRow, bool, error) {
	row := keptRow{}
	err := tx.QueryRowContext(ctx, `SELECT life, packed, packed_bytes, packed_to, last, changed, day FROM _leafen_rooms WHERE room = ?`, room).
		Scan(&row.life, &row.packed, &row.packedBytes, &row.packedTo, &row.last, &row.changed, &row.day)
	if errors.Is(err, sql.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

// readPieces are the pieces after what is packed: every one of them, or an error.
func readPieces(ctx context.Context, tx *sql.Tx, room string, row keptRow) ([][]byte, error) {
	rows, err := tx.QueryContext(ctx, `SELECT number, piece FROM _leafen_room_pieces WHERE room = ? AND number > ? ORDER BY number`, room, row.packedTo)
	if err != nil {
		return nil, err
	}
	pieces, next := [][]byte{}, row.packedTo+1
	for rows.Next() {
		number, piece := int64(0), []byte(nil)
		if err := rows.Scan(&number, &piece); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if number != next {
			return nil, errors.Join(errPiecesMissing, rows.Close())
		}
		pieces, next = append(pieces, piece), next+1
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	if next != row.last+1 {
		return nil, errPiecesMissing
	}
	return pieces, nil
}

var errPiecesMissing = errors.New("pieces of the room's document are missing from the app's data")

// keepPiece adds what changed a room's document since the last piece.
func keepPiece(ctx context.Context, tx *sql.Tx, room, life string, piece []byte, now time.Time) error {
	result, err := tx.ExecContext(ctx, `UPDATE _leafen_rooms SET last = last + 1, changed = ?, day = ?, seen = ? WHERE room = ? AND life = ?`,
		now.UnixMilli(), dayOf(now), now.UnixMilli(), room, life)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return errors.Join(errRoomRenewed, err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO _leafen_room_pieces (room, number, piece, at) SELECT room, last, ?, ? FROM _leafen_rooms WHERE room = ?`,
		piece, now.UnixMilli(), room)
	return err
}

// dayOf is the day a moment is in where the server is.
func dayOf(at time.Time) string { return at.Local().Format(time.DateOnly) }

// errRoomRenewed is a room whose document was made anew, or let go of, since.
var errRoomRenewed = errors.New("the room's document was replaced")

// keepPacked has the file name bytes as the room's document up to a piece's
// number, where it still is as it was read, and lets go of the pieces in it.
func keepPacked(ctx context.Context, tx *sql.Tx, room string, row keptRow, stored storedfiles.Stored, now time.Time) error {
	result, err := tx.ExecContext(ctx, `UPDATE _leafen_rooms SET packed = ?, packed_bytes = ?, packed_to = ? WHERE room = ? AND life = ? AND packed = ? AND packed_to = ? AND last >= ?`,
		stored.Key, stored.Size, row.last, room, row.life, row.packed, row.packedTo, row.last)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return errors.Join(errRoomRenewed, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM _leafen_room_pieces WHERE room = ? AND number <= ?`, room, row.last); err != nil {
		return err
	}
	return letGoOfBytes(ctx, tx, row.packed, now)
}

// letGoOfBytes notes that a room or a copy no longer has the bytes at a key:
// they go a day later, unless another has them.
func letGoOfBytes(ctx context.Context, tx *sql.Tx, key string, now time.Time) error {
	if key == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO _leafen_room_packed_before (stored, ends) SELECT ?1, ?2
		WHERE NOT EXISTS (SELECT 1 FROM _leafen_rooms WHERE packed = ?1) AND NOT EXISTS (SELECT 1 FROM _leafen_room_copies WHERE stored = ?1)`,
		key, now.Add(packedBeforeFor).UnixMilli())
	return err
}

// keepCopy keeps the document as it is packed now as a copy — the last of a
// day, or with no day what stood as the room is taken back to another —, and
// lets go of the oldest past keptCopies.
func keepCopy(ctx context.Context, tx *sql.Tx, room, day string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO _leafen_room_copies (room, at, day, stored, bytes)
		SELECT room, changed, ?, packed, packed_bytes FROM _leafen_rooms WHERE room = ? AND packed <> ''`, day, room); err != nil {
		return err
	}
	return dropCopies(ctx, tx, room, keptCopies, now)
}

// dropCopies lets go of a room's copies but the latest few.
func dropCopies(ctx context.Context, tx *sql.Tx, room string, keep int, now time.Time) error {
	for {
		at, stored := int64(0), ""
		err := tx.QueryRowContext(ctx, `SELECT at, stored FROM _leafen_room_copies WHERE room = ? ORDER BY at DESC LIMIT 1 OFFSET ?`, room, keep).Scan(&at, &stored)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM _leafen_room_copies WHERE room = ? AND at = ?`, room, at); err != nil {
			return err
		}
		if err := letGoOfBytes(ctx, tx, stored, now); err != nil {
			return err
		}
	}
}

// dropKept lets go of a room's document, its pieces and its copies.
func dropKept(ctx context.Context, tx *sql.Tx, room string, now time.Time) error {
	row, found, err := readKept(ctx, tx, room)
	if err != nil || !found {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM _leafen_rooms WHERE room = ?`, room); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM _leafen_room_pieces WHERE room = ?`, room); err != nil {
		return err
	}
	return errors.Join(dropCopies(ctx, tx, room, 0, now), letGoOfBytes(ctx, tx, row.packed, now))
}

// settleRooms makes every room's document of an app's file another one, as what
// the file has came back from a backup (restored_marks.go): a screen left open
// has what was changed since, and brings none of it back. Someone was last
// there now, so none goes for the time the backup lay.
func settleRooms(ctx context.Context, tx *sql.Tx, _ *installed, came cameBack, now time.Time) error {
	if came.what == restoredDrive {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE _leafen_rooms SET life = lower(hex(randomblob(9))), seen = ?`, now.UnixMilli())
	return err
}

// packedState is a document's parts as one state: merged, read into a
// document, which is the check that they hold one, and kept as that document
// writes itself — without what was deleted from it.
func packedState(parts [][]byte) ([]byte, error) {
	if len(parts) == 0 {
		return crdt.EncodeStateAsUpdateV1(crdt.New(), nil), nil
	}
	merged, err := crdt.MergeUpdatesV1(parts...)
	if err != nil {
		return nil, err
	}
	doc := crdt.New()
	if err := crdt.ApplyUpdateV1(doc, merged, nil); err != nil {
		return nil, err
	}
	if waiting := doc.PendingStats(); waiting.Items > 0 || waiting.DeleteRanges > 0 {
		return merged, nil
	}
	return crdt.EncodeStateAsUpdateV1(doc, nil), nil
}

// packedParts reads a room's stored document: what is packed, and the pieces since.
func packedParts(ctx context.Context, data *appData, area storedfiles.Area, room string) (row keptRow, found bool, parts [][]byte, err error) {
	pieces := [][]byte{}
	if err := data.looking(ctx, func(tx *sql.Tx) error {
		if row, found, err = readKept(ctx, tx, room); err != nil || !found {
			return err
		}
		pieces, err = readPieces(ctx, tx, room, row)
		return err
	}); err != nil || !found {
		return row, found, nil, err
	}
	if row.packed != "" {
		packed, err := readStored(ctx, area, row.packed)
		if err != nil {
			return row, true, nil, fmt.Errorf("the room's packed document: %w", err)
		}
		parts = append(parts, packed)
	}
	return row, true, append(parts, pieces...), nil
}

func readStored(ctx context.Context, area storedfiles.Area, key string) ([]byte, error) {
	reader, err := area.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	content, err := io.ReadAll(reader)
	return content, errors.Join(err, reader.Close())
}

// pack writes a room's document as one, and answers the room as it is then;
// the caller holds the room.
func (data *appData) pack(ctx context.Context, area storedfiles.Area, room string) (keptRow, error) {
	row, found, parts, err := packedParts(ctx, data, area, room)
	if err == nil && !found {
		err = errRoomRenewed
	}
	if err != nil {
		return row, err
	}
	if row.last == row.packedTo {
		return row, nil
	}
	state, err := packedState(parts)
	if err != nil {
		return row, err
	}
	stored, err := area.Put(ctx, bytes.NewReader(state), int64(len(state)))
	if err != nil {
		return row, err
	}
	// Bytes no room has in the end go a day after they were written (storedfiles' Sweep).
	if err := data.keeping(ctx, func(tx *sql.Tx) error { return keepPacked(ctx, tx, room, row, stored, appNow()) }); err != nil {
		return row, err
	}
	row.packed, row.packedBytes, row.packedTo = stored.Key, stored.Size, row.last
	return row, nil
}
