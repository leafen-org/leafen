package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// How far behind its server a replica's databases are. A change is in the
// database's log first; Litestream looks at the log every second and puts what
// is new in a file, and the file goes to the replica's place. So a change waits
// in the log, or in a file. The files alone were counted: a write of 455 MB,
// whose file takes half a minute to put together, waited in the log meanwhile
// while the screen said the replica was up to date, and a server lost then was
// restored without it as if nothing was missing. The same was said for as long
// as no file could be made at all, as on a full disk.
//
// All that says or goes by how far behind the replica is reads it here: the
// screen and an agent, the administrators' alert, what the replica says of
// itself to a restore and a standby (replica_contents.go, the beat), and a
// primary handing over.

const (
	// replicaLogWait is how long a database's log is waited for at a look.
	replicaLogWait = 2 * time.Second
	// replicaSendingSaid is how long a change waits before the beat says that
	// it is on its way: one that goes as they all do is there by then.
	replicaSendingSaid = 2 * replicaBeatEvery
)

// replicaDatabaseLook is how far a database and its replica are now.
type replicaDatabaseLook struct {
	// made is the last file's transaction, and gone the last there.
	made, gone ltx.TXID
	log        litestream.LogState
	// known is that all of it could be read.
	known, behind bool
}

// lookAtReplicaDatabase looks whether a database has changes its replica lacks.
// One not yet readied to be sent, as a session's first moments find a new
// replica's, has all of itself to send: taken for there, the replica was said to
// be running, 0 seconds behind, before any of the database had gone — a large
// one of a service's for minutes, of which a restore meanwhile brought nothing.
// One that can't be read isn't said to be there either.
func lookAtReplicaDatabase(database *litestream.DB) replicaDatabaseLook {
	if _, err := os.Stat(database.Path()); errors.Is(err, fs.ErrNotExist) {
		// An app removed with its data has nothing more to send.
		return replicaDatabaseLook{known: true}
	}
	ctx, end := context.WithTimeout(context.Background(), replicaLogWait)
	defer end()
	// The log before the files, and those before what is there: what was
	// written as the look began is found where it is, never between two.
	log, logErr := database.LogState(ctx)
	local, err := database.Pos()
	look := replicaDatabaseLook{made: local.TXID, gone: database.Replica.Pos().TXID, log: log,
		known: err == nil && local.TXID > 0 && logErr == nil}
	look.behind = !look.known || look.gone < look.made || log.Waits()
	return look
}

func replicaDatabaseBehind(database *litestream.DB) bool {
	return lookAtReplicaDatabase(database).behind
}

// replicaWaiting is what of a database waits, as it was found at a look, noted:
// up to the transaction to, and with inLog what the log held up to a place that
// no file has yet. All from before since is there: a change is found up to a look
// after it was saved, so that is when the look before had everything, or had
// noted what has gone by now. One a session's first look finds, atStart, may
// have waited since before the server started.
type replicaWaiting struct {
	since, noted time.Time
	atStart      bool
	to           ltx.TXID
	inLog        bool
	log          litestream.LogPlace
	// going is whether something of the database is on its way, and moved when
	// it last moved.
	going bool
	moved time.Time
}

// lacks is the transaction the replica has to go to for what waits.
func (waits replicaWaiting) lacks() ltx.TXID {
	if waits.inLog || waits.to == 0 {
		// The next file has the beginning of it at the least, the first one
		// of a database none was made of yet.
		return waits.to + 1
	}
	return waits.to
}

// next is what waits at a look now, after waits was at the one before, at looked;
// before is false where nothing waited then, and looked zero for the first look.
func (waits replicaWaiting) next(look replicaDatabaseLook, before bool, looked, now time.Time) replicaWaiting {
	if before && !look.known {
		return waits
	}
	atStart := !before && looked.IsZero()
	if atStart {
		looked = now
	}
	if !before {
		waits = replicaWaiting{noted: looked}
	}
	if before && waits.inLog {
		// The files made by now have it, or it waits on.
		waits.to, waits.inLog = look.made, !look.log.Holds(waits.log)
	}
	if !before || !waits.inLog && look.gone >= waits.to {
		waits = replicaWaiting{since: waits.noted, noted: now, atStart: atStart, to: look.made, inLog: look.known && look.log.Waits(), log: look.log.End}
	}
	return waits
}

// noteDatabaseBehind keeps, turn by turn, since when the change waiting
// longest waits, of the documents' database and of each service's: a database
// that changes all the time is behind whenever it is looked at, and each of its
// changes there within a second or two, which is no replica staying behind. It
// answers since when, zero with none, and whether all from before then is there.
func (session *replicationSession) noteDatabaseBehind(now time.Time) (longest time.Time, before bool) {
	databases := session.databases()
	looks, ways := make([]replicaDatabaseLook, len(databases)), make([]replicaDatabaseWay, len(databases))
	for at, database := range databases {
		// Whether it moves first: what gets there meanwhile was on its way.
		ways[at] = replicaDatabaseOnItsWay(database, now)
		looks[at] = lookAtReplicaDatabase(database)
	}
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	waiting := map[*litestream.DB]replicaWaiting{}
	before = true
	for at, database := range databases {
		if looks[at].gone > 0 {
			session.wentOnce[filepath.Base(database.Path())] = true
		}
		if !looks[at].behind {
			continue
		}
		waits, waited := session.waiting[database]
		waits = waits.next(looks[at], waited, session.databasesLooked, now)
		if waits.going, waits.moved = ways[at].going, later(waits.moved, ways[at].moved); ways[at].nothing {
			waits.moved = time.Time{}
		}
		waiting[database] = waits
		before = before && !waits.atStart
		if longest.IsZero() || waits.since.Before(longest) {
			longest = waits.since
		}
	}
	session.waiting, session.databaseBehindSince, session.databasesLooked = waiting, longest, now
	return longest, before
}

// databaseBehind is since when the database's change waiting longest waits,
// as last noted, zero with none.
func (session *replicationSession) databaseBehind() time.Time {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	return session.databaseBehindSince
}

// behindFor are the databases with a change that has waited for so long, each
// with the transaction that waits, as last noted.
func (session *replicationSession) behindFor(long time.Duration, now time.Time) map[string]uint64 {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	var behind map[string]uint64
	for database, waits := range session.waiting {
		if sinceBoth(waits.noted, now) < long {
			continue
		}
		if behind == nil {
			behind = map[string]uint64{}
		}
		behind[filepath.Base(database.Path())] = uint64(waits.lacks())
	}
	return behind
}

// stillBehind is behind with what the replica was said to lack before and does:
// until it is there by its number, or all of the database is. A server moved to
// another place sends its databases whole, under numbers of its own.
func (session *replicationSession) stillBehind(behind map[string]uint64) map[string]uint64 {
	session.behindMu.Lock()
	defer session.behindMu.Unlock()
	for _, database := range session.databases() {
		name := filepath.Base(database.Path())
		lacks, said := session.contents.Behind[name]
		_, waits := session.waiting[database]
		if _, again := behind[name]; again || !said || uint64(database.Replica.Pos().TXID) >= lacks ||
			!waits && !session.databasesLooked.IsZero() {
			continue
		}
		if behind == nil {
			behind = map[string]uint64{}
		}
		behind[name] = lacks
	}
	return behind
}

// staysBehind is a replica that stays behind, with why no file can be made of the
// changes that wait where that is known.
func (session *replicationSession) staysBehind() error {
	for _, database := range session.databases() {
		if err := database.StageError(); err != nil {
			return fmt.Errorf("%w: %s: %w", errReplicaStaysBehind, filepath.Base(database.Path()), err)
		}
	}
	return errReplicaStaysBehind
}

// behind is whether a database has changes the replica lacks, the documents' or
// a service's.
func (session *replicationSession) behind() bool {
	return slices.ContainsFunc(session.databases(), replicaDatabaseBehind)
}

// databases are those the session sends.
func (session *replicationSession) databases() []*litestream.DB {
	return append([]*litestream.DB{session.database}, session.services.sent()...)
}
