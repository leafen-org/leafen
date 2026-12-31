package keptroom

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// The files that are kept: made, counted and let go of.

// size is what is kept on a disk of total bytes, in whole blocks a file.
func size(total uint64) uint64 { return min(most, total/share) / pieces &^ (4<<10 - 1) * pieces }

func (room *Room) path(n int) string {
	return filepath.Join(room.folder, Name, fmt.Sprintf("%02d", n))
}

// whole says whether a file is there as it was made: not where a power cut left
// it short.
func (room *Room) whole(n int, long uint64) bool {
	info, err := os.Lstat(room.path(n))
	return err == nil && uint64(info.Size()) == long
}

// mark is an empty file beside them, there but while their room is given. It is
// let go of before any of them, so that the start after a server cut off
// meanwhile knows, however many had gone.
const mark = "kept"

func (room *Room) markGiven() { _ = os.Remove(filepath.Join(room.folder, Name, mark)) }

// markKept puts the mark there once all are there again, and says whether it is.
func (room *Room) markKept() bool {
	path := filepath.Join(room.folder, Name, mark)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o600)
	if Full(err) {
		// The files have the disk's last room, for its name too.
		room.letGo(pieces - 1)
		if file, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o600); err == nil {
			_ = writeWhole(room.path(pieces-1), room.long())
		}
	}
	if err != nil {
		room.failed(err)
		return false
	}
	return file.Close() == nil
}

func (room *Room) wasGiven() bool {
	if _, err := os.Lstat(filepath.Join(room.folder, Name)); err != nil {
		return false
	}
	_, err := os.Lstat(filepath.Join(room.folder, Name, mark))
	return errors.Is(err, fs.ErrNotExist)
}

// long is how long each file is.
func (room *Room) long() uint64 {
	_, total, _ := room.space(room.folder)
	return size(total) / pieces
}

// kept is how many files are there.
func (room *Room) kept() (files int) {
	long := room.long()
	for n := range pieces {
		if room.whole(n, long) {
			files++
		}
	}
	return files
}

// letGo gives the disk the room of all files but the first ones that stay.
func (room *Room) letGo(stays int) {
	for n := pieces - 1; n >= stays; n-- {
		if err := os.Remove(room.path(n)); Full(err) {
			// A disk that copies on write may have no room to take a name out of a
			// folder, and some to empty a file.
			_ = os.Truncate(room.path(n), 0)
		}
	}
}

// take makes the files that aren't there, one after another as long as going
// says so and the disk has room for them, leaving some of it free, and says
// whether all are. The bytes are random: a disk that packs what it holds would
// keep no room for others.
func (room *Room) take(leaves uint64, going func() bool) (all bool) {
	room.growing.Lock()
	defer room.growing.Unlock()
	return room.fill(pieces, leaves, going)
}

// fill makes the files there are to be up to a number. Called with growing held.
func (room *Room) fill(files int, leaves uint64, going func() bool) (all bool) {
	free, total, known := room.space(room.folder)
	long := size(total) / pieces
	if !known || long == 0 {
		return true
	}
	if err := os.Mkdir(filepath.Join(room.folder, Name), 0o700); err == nil {
		room.markKept()
	} else if !errors.Is(err, fs.ErrExist) {
		room.failed(err)
		return false
	}
	for n := range files {
		if room.whole(n, long) {
			continue
		}
		if free < leaves+long {
			return false
		}
		if !going() {
			// Someone deletes: what was given for them stays given, whatever was made meanwhile.
			room.mu.Lock()
			defer room.mu.Unlock()
			if room.lent {
				room.letGo(room.stays)
			}
			return false
		}
		if err := writeWhole(room.path(n), long); err != nil {
			room.failed(err)
			return false
		}
		free -= long
	}
	return true
}

// writeWhole writes one file out, whole or not at all: a disk that finds room only as
// it writes out says so here.
func writeWhole(path string, long uint64) error {
	bytes := make([]byte, long)
	_, _ = rand.Read(bytes)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(bytes)
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func (room *Room) failed(err error) {
	if room.say != nil && !Full(err) {
		room.say("the room kept for deleting on a full disk couldn't be made", "error", err)
	}
}
