// Package keptroom keeps a little of the data folder's disk back for what
// makes room on it.
//
// SQLite writes before it can let go: a row deleted goes in the write-ahead
// log first, and what is kept for a while after it was deleted — a drive's
// file for the administrator to bring back — is written once more before it
// leaves its place. So on a full disk nothing could be deleted, and the one
// thing people were told to do, to delete something, failed as everything else
// did. The server therefore keeps some files of random bytes in its data folder,
// and gives their room back to the disk for as long as someone deletes
// (MakingRoom), signs in to, or the server starts for it, while the disk has
// next to none; once they are done it empties the logs the deleting grew and
// takes the room back, as much as there is. Nothing else is given it: what
// people write goes on until the disk has no more, as it always did.
//
// It is one for the whole server, and every service's deleting asks for it
// here. The files hold nothing, and are made again as room comes back. They are
// of one small size, and what is given goes file by file: macOS's own disks
// (APFS), once full, give back nothing of a file cut short and may refuse to have
// a part taken out of one, but always let one go whole.
package keptroom

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// Name is the folder in the data folder that holds what is kept. It belongs to
// this machine: no backup, replica or restore carries it.
const Name = ".leafen-kept-room"

const (
	// most is what is kept, and share the part of a small disk it is at the most.
	most  = 32 << 20
	share = 16
	// pieces is how many files it is, rest how many of them a stop leaves for the
	// next start (LastWords), and spare how many no deletion is given: a start has
	// one of these yet, on a disk whose last deletion was cut off with all the rest
	// in a log, and the logs are emptied with the other (EmptyLog).
	pieces = 32
	rest   = 4
	spare  = 2
	// least is what is left to everyone else as they are made, or made again: the
	// last of a disk isn't taken from them for it. With less than that
	// the disk has next to none. Most of it is for a disk that says it has some
	// and gives none of it: macOS's own (APFS) refuses every write with as much as
	// 36 MB free by its word, measured on disks of 1 GB to some hundreds.
	least = 56 << 20
	// quiet is how long after the last deleting the room is taken back, for a
	// deletion's own write to be kept, and for the next one.
	quiet = 2 * time.Second
	// again is how often the files and the disk are looked at, and looks how often
	// the disk is while someone deletes.
	again = time.Minute
	looks = 50 * time.Millisecond
	// long is how long a database's log grows on a disk that is short before it is
	// emptied. It starts over only as nobody reads it, and with someone always
	// reading it took all the room a deletion had; and left as long as it once
	// was, it takes changes on a disk that has no room to put them in their file,
	// after which no deletion of any size gives anything back.
	long = 4 << 20
	// emptied is how often a log someone reads is tried again before the room
	// is taken back without its.
	emptied = 20
)

// Room is the room kept on the disk of one data folder.
type Room struct {
	folder string
	// space is the disk's free room and its size, false where it can't be read.
	space func(folder string) (free, total uint64, known bool)
	say   func(message string, args ...any)

	mu sync.Mutex
	// making is how many delete now, last how many of them are a stop's last
	// words, given that the room is the disk's until all of it is kept again, stays
	// how many files are kept meanwhile, and left what was free just before it was
	// given, which is what everyone else is left as it is taken back. It is lent
	// until what there is of it was taken back.
	making, last int
	given, lent  bool
	// starting says the server still starts, and emptying that a log is emptied
	// with one of the files' room (EmptyLog).
	starting, emptying bool
	stays              int
	left               uint64
	// asked counts the deletings begun, so that taking back sees one that came.
	asked uint64
	// looking says the disk is being looked at (lookAgain), and back is when the
	// room is taken back.
	looking bool
	back    *time.Timer
	over    bool
	stop    context.CancelFunc
	until   context.Context
	// growing is held by whoever makes the files, and working by what looks
	// at the databases' logs.
	growing sync.Mutex
	working sync.WaitGroup
}

var current atomic.Pointer[Room]

// Keep keeps room on the disk of a data folder from now on, for the server
// that serves it. On a disk already short what is kept is given to the start
// itself, which opens the databases: a server that couldn't start would leave
// no one to delete anything. started says it is over.
func Keep(folder string, space func(folder string) (free, total uint64, known bool), say func(message string, args ...any)) (room *Room, started func()) {
	if before := current.Load(); before != nil {
		before.Close()()
	}
	room = &Room{folder: folder, space: space, say: say}
	// Given as the last server was cut off, or as it stopped: what the disk has free
	// since is that, no more of it anyone else's.
	room.given = room.wasGiven()
	room.lent = room.given
	room.until, room.stop = context.WithCancel(context.Background())
	room.starting = true
	done := room.begin()
	started = func() {
		room.mu.Lock()
		room.starting = false
		room.mu.Unlock()
		done()
	}
	current.Store(room)
	return room, started
}

// Close ends the keeping as the server stops, before its databases close, which
// nothing here has open from then on. What was given is taken back by closed,
// once they have: a log goes in its file as that closes, and takes room for it.
func (room *Room) Close() (closed func()) {
	current.CompareAndSwap(room, nil)
	room.mu.Lock()
	given, over := room.given, room.over
	room.over = true
	stopped(room.back)
	room.mu.Unlock()
	room.stop()
	room.working.Wait()
	return func() {
		if given && !over {
			room.take(room.leaves(), func() bool { return true })
		}
	}
}

func stopped(timer *time.Timer) {
	if timer != nil {
		timer.Stop()
	}
}

// MakingRoom says that something is being deleted, or on its way to it, until
// done: on a disk that is short of room, or comes to be meanwhile, what is
// kept is the disk's to use. It costs next to nothing where there is room.
func MakingRoom() (done func()) {
	room := current.Load()
	if room == nil {
		return func() {}
	}
	return room.begin()
}

// Deleting runs a turn of work that deletes what came due, by itself and now and
// then, and once more with the kept room given where the disk had none for it:
// what looks and mostly finds nothing asks for none.
func Deleting[T any](turn func() (T, error)) (T, error) {
	done, err := turn()
	if !Full(err) {
		return done, err
	}
	defer MakingRoom()()
	return turn()
}

// LastWords is MakingRoom for what people wrote that a stopping server hasn't
// saved and holds nowhere else. A part stays kept: with all of it gone the next
// start on a disk that is still full answers no one, who could make room there.
func LastWords() (done func()) {
	room := current.Load()
	if room == nil {
		return func() {}
	}
	room.mu.Lock()
	room.last++
	room.mu.Unlock()
	making := room.begin()
	return sync.OnceFunc(func() {
		making()
		room.mu.Lock()
		room.last--
		room.mu.Unlock()
	})
}

type refusals struct{}

// Sweeping is Deleting for a turn that goes past what it couldn't delete and
// answers with no error: the writes it makes say on its context that the disk
// had no room for them (Refused), and it goes over what is left once more.
func Sweeping(ctx context.Context, turn func(ctx context.Context)) {
	refused := &atomic.Bool{}
	turn(context.WithValue(ctx, refusals{}, refused))
	if !refused.Load() {
		return
	}
	defer MakingRoom()()
	turn(ctx)
}

// Refused says how a write ended to the sweep it is part of, if it is of one.
func Refused(ctx context.Context, err error) {
	if refused, sweeping := ctx.Value(refusals{}).(*atomic.Bool); sweeping && Full(err) {
		refused.Store(true)
	}
}

// Short says the disk has so little room, what is kept counted, that work which
// deletes much takes it in small steps, whose logs are small.
func Short() bool {
	room := current.Load()
	return room != nil && room.short()
}

// Lent says that the disk's free room is what was kept, given to whoever deletes
// or to the server's start and not taken back yet: what waits for room to write
// something else waits until it is.
func Lent() bool {
	room := current.Load()
	if room == nil {
		return false
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	return room.lent || room.emptying
}

// Bytes is what is kept on the disk of a data folder now, which counts as free
// where the disk's room is read for people: it is no one's data.
func Bytes(folder string) (bytes uint64) {
	files, _ := os.ReadDir(filepath.Join(folder, Name))
	for _, file := range files {
		if info, err := file.Info(); err == nil && info.Mode().IsRegular() {
			bytes += uint64(info.Size())
		}
	}
	return bytes
}

// short is asked of the disk as it is: with less than what is kept twice over
// and what is left to everyone else, what a large deletion writes may not fit.
func (room *Room) short() bool {
	free, total, known := room.space(room.folder)
	return known && free+Bytes(room.folder) < 2*size(total)+least
}

func (room *Room) begin() (done func()) {
	room.mu.Lock()
	defer room.mu.Unlock()
	room.making++
	room.asked++
	stopped(room.back)
	room.give()
	if !room.looking && !room.over {
		room.looking = true
		time.AfterFunc(looks, room.lookAgain)
	}
	return sync.OnceFunc(room.end)
}

// give gives the kept room to a disk with less free than is left to everyone
// else: a deletion that fits in more needs none of it, and what is given anyone
// may take. Called with mu held.
func (room *Room) give() {
	free, _, known := room.space(room.folder)
	stays := spare
	if room.starting {
		stays--
	} else if room.making == room.last {
		stays = rest
	}
	if room.over || !known || free >= least || room.kept() <= stays {
		return
	}
	if !room.given {
		room.markGiven()
		room.given, room.left = true, free
	}
	room.letGo(stays)
	room.stays, room.lent = stays, true
}

// lookAgain sees a disk that came to be short while someone deletes, and keeps
// the logs from taking the room of what they are of.
func (room *Room) lookAgain() {
	room.mu.Lock()
	room.looking = room.making > 0 && !room.over
	if !room.looking {
		room.mu.Unlock()
		return
	}
	room.give()
	room.working.Add(1)
	room.mu.Unlock()
	defer room.working.Done()
	if room.short() {
		for _, name := range datafiles.Names() {
			path := filepath.Join(room.folder, name)
			if log, err := os.Stat(path + "-wal"); err == nil && log.Size() > long {
				// One someone reads now is tried again at the next look.
				_, _ = room.emptyLog(room.until, path)
			}
		}
	}
	time.AfterFunc(looks, room.lookAgain)
}

func (room *Room) end() {
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.making--; room.making > 0 || room.over {
		return
	}
	room.back = time.AfterFunc(quiet, room.takeBack)
}

// takeBack makes the files again, unless someone deletes: with what is
// left of its room at once, and then with what the logs the deleting grew give
// back. It looks again from then on, now and then.
func (room *Room) takeBack() {
	room.mu.Lock()
	if room.over {
		room.mu.Unlock()
		return
	}
	asked, given := room.asked, room.given
	room.working.Add(1)
	room.mu.Unlock()
	defer room.working.Done()
	none := func() bool {
		room.mu.Lock()
		defer room.mu.Unlock()
		return room.making == 0 && !room.over && room.asked == asked
	}
	whole := room.take(room.leaves(), none)
	if given || room.short() {
		room.emptyLogs(none)
		whole = room.take(room.leaves(), none)
	}
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.making > 0 || room.over || room.asked != asked {
		return
	}
	room.lent = false
	if whole && room.markKept() {
		room.given = false
	}
	room.back = time.AfterFunc(again, room.takeBack)
}

// leaves is what stays free for everyone else as the file grows: what was free
// before its room was given, and no more than some of it.
func (room *Room) leaves() uint64 {
	room.mu.Lock()
	defer room.mu.Unlock()
	if room.given {
		return min(least, room.left)
	}
	return least
}
