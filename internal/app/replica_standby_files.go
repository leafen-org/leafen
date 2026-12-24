package app

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"time"
)

// A standby receives the replica's files beside its turns. A large file on a
// slow line takes its time, hours for a whole library, and the turn it came in
// did nothing else meanwhile: the standby's own beat stood still, so its
// primary said the standby was gone and told the administrators, and a primary
// that died then was seen only once the file was there.
//
// When a standby takes over stays as it was: never while files are on their
// way, and only once what the list held came whole. So a takeover begins with
// nothing writing into the folder it switches in (takesOver).

// standbyFilesSoon is how long a turn waits for the files it asks for: with
// little or nothing new they are there by then, and the turn knows.
const standbyFilesSoon = 500 * time.Millisecond

// standbyReceiving is a standby's receiving of files.
type standbyReceiving struct {
	// named is that the one under way looks for the files the databases name.
	named bool
	// ended gets how the one under way ended; nil with none.
	ended chan error
	// whole says that the last one brought all that the list held.
	whole bool
	// coming is what the one under way has still to bring.
	coming *standbyComing
}

// standbyComing is what of the replica's files a standby has still to receive,
// as it receives them.
type standbyComing struct {
	files, bytes atomic.Int64
	// came is what has come since began, for about how long the rest takes.
	began time.Time
	came  atomic.Int64
}

// comingPaceAfter is how long files come before their pace says how long the
// rest takes.
const comingPaceAfter = 5 * time.Second

// left is what is still to come, and about how long it takes at the pace what
// came did; nothing with no files coming.
func (coming *standbyComing) left(now time.Time) replicaFilesLeft {
	if coming == nil {
		return replicaFilesLeft{}
	}
	left := replicaFilesLeft{Files: int(coming.files.Load()), Bytes: max(coming.bytes.Load(), 0)}
	if took, came := now.Sub(coming.began), coming.came.Load(); left.Files > 0 && took >= comingPaceAfter && came > 0 {
		left.Seconds = max(1, int(float64(left.Bytes)/float64(came)*took.Seconds()))
	}
	return left
}

// comingReader is a file as it comes.
type comingReader struct {
	io.Reader
	coming *standbyComing
}

func (reader comingReader) Read(buffer []byte) (int, error) {
	read, err := reader.Reader.Read(buffer)
	reader.coming.bytes.Add(int64(-read))
	reader.coming.came.Add(int64(read))
	return read, err
}

// takesOver says whether a takeover may begin now.
func (session *standbySession) takesOver() bool {
	return session.receiving.ended == nil && session.receiving.whole && session.lacks == nil && session.databasesHere() && session.filesKnown()
}

// filesReceived hears how the receiving under way ended, waiting for it for as
// long as given. One cut short to ask its place anew isn't a failure.
func (session *standbySession) filesReceived(wait time.Duration) error {
	if session.receiving.ended == nil {
		return nil
	}
	select {
	case err := <-session.receiving.ended:
		// The next begins a while on: a takeover that waited for this one goes first.
		named := session.receiving.named
		session.receiving, session.lastFiles = standbyReceiving{whole: err == nil}, time.Now()
		if errors.Is(err, errReplicaPlaceAnew) || errors.Is(err, errStandbyReadingAnew) {
			return nil
		}
		// What the replica lacks keeps nothing else from being followed
		// (replica_standby_lacks.go).
		if lacks := lacksOnly(err); err == nil || lacks != nil {
			session.namedLooked = session.namedLooked || named
			session.noteFiles(lacks)
			return nil
		}
		return err
	case <-time.After(wait):
		return nil
	}
}

// receiveFiles begins to bring the files to the replica's list, with none under
// way.
func (session *standbySession) receiveFiles() error {
	if session.receiving.ended != nil {
		return nil
	}
	ended, coming := make(chan error, 1), &standbyComing{began: time.Now()}
	session.receiving.ended, session.receiving.coming, session.receiving.named = ended, coming, session.askNamed.Load()
	go func() { ended <- session.receiveFilesNow(coming) }()
	return session.filesReceived(standbyFilesSoon)
}

// receiveFilesNow asks the place over a connection of its own, which is cut
// alone once the place answers others and not it (besidePlace): the turns go on
// hearing the place, so they don't tell.
func (session *standbySession) receiveFilesNow(coming *standbyComing) error {
	ctx, cut := context.WithCancel(session.ctx)
	defer cut()
	began, heard := time.Now(), &replicaPlaceHeard{}
	return session.runner.besidePlace(ctx, replicaPlaceWait{where: "standby files", stored: session.stored, cut: cut,
		silentSince: func(now time.Time) time.Time { return heard.silentSince(began, now) },
		silent:      func(time.Time) {}, going: func() {},
	}, func() error {
		store, err := openScheduledBackupStore(ctx, session.runner.app, session.stored)
		if err != nil {
			return err
		}
		defer closeScheduledBackupStore(store)
		return session.syncFiles(storeReadUntil{heard.over(store), ctx}, coming)
	})
}

// stopReceiving waits for the receiving under way, whose place has ended.
func (session *standbySession) stopReceiving() {
	if session.receiving.ended != nil {
		<-session.receiving.ended
		session.receiving = standbyReceiving{}
	}
}

// syncFiles brings the followed files to the list of the replica in store. What
// is still to come is counted in coming first. Once every file came, only the
// paths the list's new pieces name are looked at (replica_files_followed.go).
func (session *standbySession) syncFiles(store scheduledBackupStore, coming *standbyComing) (err error) {
	named := session.askNamed.Load()
	if named && !session.namedLooked {
		// Its list says nothing new; the databases do.
		session.listed = replicaFilesFollowed{}
	}
	turn, err := session.listed.readOn(store, scheduledBackupRootName, session.key, session.runner.app.DataDir())
	defer turn.drop()
	if err != nil {
		session.listed.done(turn, false)
		return err
	}
	if turn.unchanged() {
		return nil
	}
	wentBack := false
	if turn.all {
		// An older list lets go of none of what came after it.
		older, err := session.placeOlder(session.ctx, store)
		if err != nil || older != nil {
			session.listed.done(turn, false)
			if err == nil {
				err = session.bringNamed(store, coming)
			}
			return err
		}
		session.named = standbyNamed{}
		wentBack = session.listWentBack(turn.pieces)
		turn.listed.gap = turn.listed.gap || wentBack
	}
	defer func() {
		if err == nil || lacksOnly(err) != nil {
			err = errors.Join(err, session.noteListed(turn.pieces))
		}
		session.listed.done(turn, err == nil)
	}()
	if len(turn.pieces) == 0 {
		// A place that went for a moment has no list, and lets no file go.
		if pieces, err := replicaFilePiecesHere(store, scheduledBackupRootName, session.key); err != nil {
			return err
		} else if len(pieces) > 0 {
			return errReplicaMissing
		}
	}
	bringing := &standbyBringing{session: session, store: store, coming: coming, gap: turn.listed.gap, lacking: &replicaLacks{}}
	if err := turn.changes(session.applied, func(change standbyFileChange) error {
		if change.listed {
			coming.files.Add(1)
			coming.bytes.Add(change.entry.Bytes)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := turn.changes(session.applied, bringing.add); err != nil {
		return err
	}
	// A replica chosen over what is here ends where it ends.
	session.listGap = bringing.gap && !(wentBack && session.fromReplica)
	if bringing.gap || named {
		if err := bringing.askRecords(session.ctx, turn.listed); err != nil {
			return err
		}
	}
	return errors.Join(bringing.bring(), bringing.lacked(session.ctx))
}
