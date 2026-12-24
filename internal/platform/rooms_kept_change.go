package platform

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"strings"
	"time"

	"leafen.org/leafen/internal/approoms"
)

// A kept room's document let go of (leafen_room_remove's drop) or taken back to
// one of its copies: it is another document from then on, which no screen that
// had the one before brings anything into.

// appOf is the app a room's name on the server is of, for the log: the app's
// own name for the room is its people's words, and isn't written there.
func appOf(name string) string {
	parts := strings.Split(name, ".")
	return strings.Join(parts[1:max(len(parts)-2, 1)], ".")
}

// hold keeps everyone out of a room while change makes its document another
// one, or none: those there are cut off, and what they changed is written first.
func (kept *keptRooms) hold(app *installed, room string, change func() error) error {
	name := approoms.Name(app.manifest.ID, "", room)
	kept.mu.Lock()
	if kept.held[name] {
		kept.mu.Unlock()
		return errRoomHeld
	}
	kept.held[name] = true
	kept.mu.Unlock()
	defer func() {
		kept.mu.Lock()
		delete(kept.held, name)
		kept.mu.Unlock()
	}()
	if err := kept.service.rooms.CloseRoom(name); err != nil {
		return err
	}
	if open := kept.open(name); open != nil {
		if !open.save(true) {
			return errors.New("what was changed in the room couldn't be written")
		}
		kept.forget(open)
	}
	return change()
}

// drop closes a room and lets go of its document and its copies.
func (kept *keptRooms) drop(ctx context.Context, app *installed, room string) error {
	if open := kept.open(approoms.Name(app.manifest.ID, "", room)); open != nil {
		open.mu.Lock()
		open.dropped, open.waiting, open.waitingBytes = true, nil, 0
		open.mu.Unlock()
	}
	return kept.hold(app, room, func() error {
		defer app.data.letGo()
		return app.data.keeping(ctx, func(tx *sql.Tx) error { return dropKept(ctx, tx, room, appNow()) })
	})
}

// dropUnseen lets go of a room no one was in since a moment, and only of such a one.
func (kept *keptRooms) dropUnseen(ctx context.Context, app *installed, room string, since time.Time) error {
	return kept.hold(app, room, func() error {
		return app.data.keeping(ctx, func(tx *sql.Tx) error {
			seen := false
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM _leafen_rooms WHERE room = ? AND seen >= ?)`, room, since.UnixMilli()).Scan(&seen); err != nil || seen {
				return err
			}
			defer app.data.letGo()
			return dropKept(ctx, tx, room, appNow())
		})
	})
}

// errNoCopy is a copy that isn't there any more.
var errNoCopy = errors.New("the room has no such copy")

// takeBack makes a room's document what one of its copies has, what stood until
// now kept as a copy too. One whose own bytes aren't there — a backup of the
// files from another day than the data's — opens for no one, and is what its
// copies are for: it is taken back with nothing of it to keep.
func (kept *keptRooms) takeBack(ctx context.Context, app *installed, room string, at int64) error {
	area, keeps := roomFiles(app.manifest.Slug)
	if !keeps || app.data == nil {
		return errDataClosed
	}
	return kept.hold(app, room, func() error {
		_, err := app.data.pack(ctx, area, room)
		lost := errors.Is(err, fs.ErrNotExist)
		if err != nil && !lost && !errors.Is(err, errRoomRenewed) {
			return err
		}
		stored, bytes, err := app.data.copyOf(ctx, room, at)
		if err != nil {
			return err
		}
		// Read before the room is made of it: one that can't be is no document to go back to.
		if _, err := readStored(ctx, area, stored); errors.Is(err, fs.ErrNotExist) {
			return errNoCopy
		} else if err != nil {
			return err
		}
		return app.data.keeping(ctx, func(tx *sql.Tx) error {
			now := appNow()
			before, _, err := readKept(ctx, tx, room)
			if err != nil {
				return err
			}
			// What stands now is kept, unless a copy has it already: going back and forth pushes out no day's.
			held := false
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM _leafen_room_copies WHERE room = ? AND stored = ?)`, room, before.packed).Scan(&held); err != nil {
				return err
			}
			if lost {
				// What was changed since its bytes were written is nothing without them.
				if _, err := tx.ExecContext(ctx, `DELETE FROM _leafen_room_pieces WHERE room = ?`, room); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _leafen_rooms SET packed_to = last WHERE room = ?`, room); err != nil {
					return err
				}
			}
			if !held && !lost {
				if err := keepCopy(ctx, tx, room, "", now); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE _leafen_rooms SET life = ?, packed = ?, packed_bytes = ?, changed = ?, day = ?, seen = ? WHERE room = ?`,
				newLife(), stored, bytes, now.UnixMilli(), dayOf(now), now.UnixMilli(), room); err != nil {
				return err
			}
			return letGoOfBytes(ctx, tx, before.packed, now)
		})
	})
}

// copyOf is where a room's copy of a moment is, and how large.
func (data *appData) copyOf(ctx context.Context, room string, at int64) (stored string, bytes int64, err error) {
	err = data.looking(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT stored, bytes FROM _leafen_room_copies WHERE room = ? AND at = ?`, room, at).Scan(&stored, &bytes)
	})
	if errors.Is(err, sql.ErrNoRows) {
		err = errNoCopy
	}
	return stored, bytes, err
}
