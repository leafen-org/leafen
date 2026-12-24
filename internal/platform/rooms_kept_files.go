package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// Where the packed documents of an app's kept rooms are: an area of the
// large-file folder for each app, under the name its data file goes by
// (platform-app-<slug>), so the two are backed up, restored and followed by a
// replica together — one app's alone too. The app's file has the keys. The
// drive has no part in it: rooms are kept with the drive off.

// roomBytes is the platform whose apps' files say which bytes are theirs, for
// the areas, which are there before it is.
var roomBytes atomic.Pointer[Service]

// roomFiles is an app's area, false for one that has none.
func roomFiles(slug string) (storedfiles.Area, bool) { return storedfiles.Lookup(appFilePrefix + slug) }

// registerRoomFiles gives an app its area, as its file is registered.
func registerRoomFiles(slug string) {
	name := appFilePrefix + slug
	storedfiles.Register(name, func(ctx context.Context, key string) (bool, error) {
		service := roomBytes.Load()
		if service == nil {
			return false, errDataClosed
		}
		return service.holdsRoomBytes(ctx, slug, key)
	})
	storedfiles.Releases(name, storedfiles.Released{
		Taken: func(ctx context.Context, after int64, most int) ([]storedfiles.Release, error) {
			if service := roomBytes.Load(); service != nil {
				return service.releasedRoomBytes(ctx, slug, after, most)
			}
			return nil, nil
		},
		Done: func(ctx context.Context, seqs []int64) error {
			service := roomBytes.Load()
			if service == nil {
				return errDataClosed
			}
			app, held := service.app(slug)
			if !held || app.data == nil {
				return errDataClosed
			}
			return app.data.keeping(ctx, func(tx *sql.Tx) error {
				for _, seq := range seqs {
					if _, err := tx.ExecContext(ctx, `DELETE FROM _leafen_room_packed_before WHERE seq = ?`, seq); err != nil {
						return err
					}
				}
				return nil
			})
		},
	})
}

// roomKeysQuery is every key an app's file has, but those whose day passed.
const roomKeysQuery = `SELECT packed AS stored FROM _leafen_rooms WHERE packed <> '' UNION SELECT stored FROM _leafen_room_copies
	UNION SELECT stored FROM _leafen_room_packed_before WHERE ends > CAST(strftime('%s', 'now') AS INTEGER) * 1000`

// hasRooms says an app's file has the tables its kept rooms are in.
func hasRooms(ctx context.Context, file asksFile) (has bool, err error) {
	err = file.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = '_leafen_room_packed_before')`).Scan(&has)
	return has, err
}

// storedRoomKeys are some of the keys an app's file has, for a copy of the data
// folder to tell whether the disk their bytes are on is away (datafiles.File.Stored).
func storedRoomKeys(ctx context.Context, db *sql.DB, most int) ([]string, error) {
	if has, err := hasRooms(ctx, db); err != nil || !has {
		return nil, err
	}
	return datafiles.QueryStored(`SELECT packed FROM _leafen_rooms WHERE packed <> '' LIMIT ?`)(ctx, db, most)
}

// asksFile is what asks an app's file: its database, or a connection of its own to it.
type asksFile interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// readingData asks an app's file, installed or removed with its data kept.
func (service *Service) readingData(ctx context.Context, slug string, ask func(file asksFile) error) error {
	if app, held := service.app(slug); held {
		if app.data == nil {
			return errDataClosed
		}
		reader, err := app.data.readers.take(ctx)
		if err != nil {
			return err
		}
		defer app.data.readers.give(reader)
		return ask(reader.conn)
	}
	db, err := datafiles.OpenDatabase("file:" + service.appFile(slug) + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return ask(db)
}

// holdsRoomBytes says whether an app's file has a key; one that can't be read keeps its bytes.
func (service *Service) holdsRoomBytes(ctx context.Context, slug, key string) (holds bool, err error) {
	err = service.readingData(ctx, slug, func(file asksFile) error {
		has, err := hasRooms(ctx, file)
		if err != nil || !has {
			return err
		}
		return file.QueryRowContext(ctx, `SELECT ? IN (`+roomKeysQuery+`)`, key).Scan(&holds)
	})
	return holds, err
}

// releasedRoomBytes are the keys an app's file let go of whose day passed.
func (service *Service) releasedRoomBytes(ctx context.Context, slug string, after int64, most int) ([]storedfiles.Release, error) {
	app, held := service.app(slug)
	if !held || app.data == nil {
		return nil, nil
	}
	released := []storedfiles.Release{}
	err := service.readingData(ctx, slug, func(file asksFile) error {
		has, err := hasRooms(ctx, file)
		if err != nil || !has {
			return err
		}
		found, err := file.QueryContext(ctx, `SELECT seq, stored FROM _leafen_room_packed_before WHERE seq > ? AND ends <= ? ORDER BY seq LIMIT ?`, after, appNow().UnixMilli(), most)
		if err != nil {
			return err
		}
		for found.Next() {
			each := storedfiles.Release{}
			if err := found.Scan(&each.Seq, &each.Key); err != nil {
				return errors.Join(err, found.Close())
			}
			released = append(released, each)
		}
		return errors.Join(found.Err(), found.Close())
	})
	return released, err
}

// roomsKeptFor is how long a room stays after someone was last there, 0 for good.
func (manifest Manifest) roomsKeptFor() time.Duration {
	switch partOf(manifest.Realtime).Keep {
	case "1d":
		return 24 * time.Hour
	case "30d":
		return 30 * 24 * time.Hour
	}
	return 0
}

const (
	// roomsLookEvery is how often the kept rooms are looked over, and
	// roomsLookFirst how long after the server starts: people come back to
	// theirs first, however long it was off.
	roomsLookEvery = time.Hour
	roomsLookFirst = 10 * time.Minute
)

// lookOverRooms lets go of the rooms whose time passed with no one there, and
// notes that those who are in one are.
func (service *Service) lookOverRooms(ctx context.Context) {
	now := appNow()
	if now.Before(service.roomsLook) {
		return
	}
	service.roomsLook = now.Add(roomsLookEvery)
	go guarded("the kept rooms looked over", func() { service.endPassedRooms(ctx, now) })
}

func (service *Service) endPassedRooms(ctx context.Context, now time.Time) {
	for _, app := range service.installedApps() {
		if app.data == nil || partOf(app.manifest.Realtime).Keep == "" {
			continue
		}
		inside := service.kept.inside(app)
		passed, err := []string{}, app.data.keeping(ctx, func(tx *sql.Tx) error {
			for _, room := range inside {
				if _, err := tx.ExecContext(ctx, `UPDATE _leafen_rooms SET seen = ? WHERE room = ?`, now.UnixMilli(), room); err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			passed, err = service.passedRooms(ctx, app, now)
		}
		for _, room := range passed {
			if err == nil && ctx.Err() == nil && !slices.Contains(inside, room) {
				err = service.kept.dropUnseen(ctx, app, room, now)
			}
		}
		if err != nil && ctx.Err() == nil {
			panicLog.Warn("leafen app rooms not looked over; they are again in an hour", "service", Name, "app", app.manifest.ID, "error", err)
		}
	}
}

// passedRooms are an app's rooms whose time passed, and those nothing was put in that no one came back to.
func (service *Service) passedRooms(ctx context.Context, app *installed, now time.Time) ([]string, error) {
	passed, before := []string{}, int64(0)
	if keep := app.manifest.roomsKeptFor(); keep > 0 {
		before = now.Add(-keep).UnixMilli()
	}
	err := app.data.looking(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT room FROM _leafen_rooms WHERE seen < ? OR last = 0 AND packed = '' AND seen < ? ORDER BY seen LIMIT 500`,
			before, now.Add(-emptyRoomFor).UnixMilli())
		if err != nil {
			return err
		}
		for rows.Next() {
			room := ""
			if err := rows.Scan(&room); err != nil {
				return errors.Join(err, rows.Close())
			}
			passed = append(passed, room)
		}
		return errors.Join(rows.Err(), rows.Close())
	})
	return passed, err
}

// inside are the kept rooms of an app's that are open, by its own names.
func (kept *keptRooms) inside(app *installed) []string {
	prefix, rooms := approoms.Name(app.manifest.ID, "", ""), []string{}
	kept.mu.Lock()
	defer kept.mu.Unlock()
	for name, room := range kept.rooms {
		if strings.HasPrefix(name, prefix) {
			rooms = append(rooms, room.room)
		}
	}
	return rooms
}

// roomCopy is one of a room's copies, as the administration shows it.
type roomCopy struct {
	At    int64  `json:"at"`
	Day   string `json:"day,omitempty"`
	Bytes int64  `json:"bytes"`
}

// roomKept is a kept room, as the administration shows it: nothing of what is in it.
type roomKept struct {
	Room    string     `json:"room"`
	Bytes   int64      `json:"bytes"`
	Changed int64      `json:"changed"`
	Open    bool       `json:"open"`
	Copies  []roomCopy `json:"copies"`
}

// keptRoomsShown is how many rooms one answer has.
const keptRoomsShown = 200

// keptList are an app's kept rooms, the last changed first, whose names have
// the words asked for, and whether there are more.
func (service *Service) keptList(ctx context.Context, app *installed, words string) (rooms []roomKept, more bool, err error) {
	rooms, inside := []roomKept{}, service.kept.inside(app)
	err = app.data.looking(ctx, func(tx *sql.Tx) error {
		found, err := tx.QueryContext(ctx, `SELECT room, packed_bytes + COALESCE((SELECT SUM(length(piece)) FROM _leafen_room_pieces AS pieces WHERE pieces.room = rooms.room), 0), changed
			FROM _leafen_rooms AS rooms WHERE last > 0 AND instr(lower(room), lower(?)) > 0 ORDER BY changed DESC, room LIMIT ?`, words, keptRoomsShown+1)
		if err != nil {
			return err
		}
		for found.Next() {
			each := roomKept{Copies: []roomCopy{}}
			if err := found.Scan(&each.Room, &each.Bytes, &each.Changed); err != nil {
				return errors.Join(err, found.Close())
			}
			each.Open = slices.Contains(inside, each.Room)
			rooms = append(rooms, each)
		}
		if err := errors.Join(found.Err(), found.Close()); err != nil {
			return err
		}
		if more = len(rooms) > keptRoomsShown; more {
			rooms = rooms[:keptRoomsShown]
		}
		for index := range rooms {
			copies, err := tx.QueryContext(ctx, `SELECT at, day, bytes FROM _leafen_room_copies WHERE room = ? ORDER BY at DESC`, rooms[index].Room)
			if err != nil {
				return err
			}
			for copies.Next() {
				each := roomCopy{}
				if err := copies.Scan(&each.At, &each.Day, &each.Bytes); err != nil {
					return errors.Join(err, copies.Close())
				}
				rooms[index].Copies = append(rooms[index].Copies, each)
			}
			if err := errors.Join(copies.Err(), copies.Close()); err != nil {
				return err
			}
		}
		return nil
	})
	return rooms, more, err
}

// roomsStorage is how much an app's packed documents and their copies take.
func (service *Service) roomsStorage(ctx context.Context, slug string) (bytes int64) {
	app, held := service.app(slug)
	if !held || app.data == nil || partOf(app.manifest.Realtime).Keep == "" {
		return 0
	}
	// dropped read: a size shown is as good as what can be read of it
	_ = service.readingData(ctx, slug, func(file asksFile) error {
		return file.QueryRowContext(ctx, `SELECT COALESCE(SUM(bytes), 0) FROM (SELECT packed AS stored, packed_bytes AS bytes FROM _leafen_rooms WHERE packed <> ''
			UNION SELECT stored, bytes FROM _leafen_room_copies)`).Scan(&bytes)
	})
	return bytes
}

// emptyRoomFiles lets go of every packed document of an app whose data is emptied.
func emptyRoomFiles(ctx context.Context, slug string) error {
	area, keeps := roomFiles(slug)
	if !keeps {
		return nil
	}
	if err := area.Clear(ctx); err != nil {
		return fmt.Errorf("the documents of the app's rooms: %w", err)
	}
	return nil
}
