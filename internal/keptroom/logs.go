package keptroom

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// The databases' logs on a disk that is short: what they hold of its room.

// emptyLogs empties the databases' logs, each of which stays as long as its
// longest change was: all of them where the room was given, which went there,
// and otherwise the long ones. Someone who reads one is waited for a little
// while, as long as going says so.
func (room *Room) emptyLogs(going func() bool) {
	room.mu.Lock()
	most := int64(long)
	if room.given {
		most = 0
	}
	room.mu.Unlock()
	waiting := datafiles.Names()
	for range emptied {
		var held []string
		for _, name := range waiting {
			path := filepath.Join(room.folder, name)
			if log, err := os.Stat(path + "-wal"); err != nil || log.Size() <= most {
				continue
			}
			if !going() {
				return
			}
			// One that can't be emptied now is as one someone reads.
			if gone, err := room.emptyLog(room.until, path); err != nil || !gone {
				held = append(held, name)
			}
		}
		if waiting = held; len(waiting) == 0 {
			return
		}
		select {
		case <-room.until.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// EmptyLog is datafiles.EmptyLog with a little of the kept room free meanwhile, on
// a disk that is short. A full disk of macOS's (APFS) with not one block left keeps
// the room of a file cut short tied to that file, though it is empty: what the
// databases' logs were emptied for went nowhere, and was gone as it was taken back.
func EmptyLog(ctx context.Context, path string) (gone bool, err error) {
	room := current.Load()
	if room == nil {
		return datafiles.EmptyLog(ctx, path)
	}
	return room.emptyLog(ctx, path)
}

func (room *Room) emptyLog(ctx context.Context, path string) (gone bool, err error) {
	room.growing.Lock()
	defer room.growing.Unlock()
	files := room.kept()
	if !tiesRoom || !room.short() || files == 0 {
		return datafiles.EmptyLog(ctx, path)
	}
	room.mu.Lock()
	room.emptying = true
	room.letGo(files - 1)
	room.mu.Unlock()
	defer func() {
		room.fill(files, 0, func() bool { return true })
		room.mu.Lock()
		room.emptying = false
		room.mu.Unlock()
	}()
	return datafiles.EmptyLog(ctx, path)
}
