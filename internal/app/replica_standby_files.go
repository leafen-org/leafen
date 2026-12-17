package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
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
	return session.receiving.ended == nil && session.receiving.whole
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
		session.receiving, session.lastFiles = standbyReceiving{whole: err == nil}, time.Now()
		if errors.Is(err, errReplicaPlaceAnew) {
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
	session.receiving.ended, session.receiving.coming = ended, coming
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

// syncFiles brings the followed files to the list of the replica in store. Each
// is on the applied list once it is whole on the disk, and the list is kept
// however the rest goes, so a file received isn't received again. What is still
// to come is counted in coming.
func (session *standbySession) syncFiles(store scheduledBackupStore, coming *standbyComing) (err error) {
	held, err := readReplicaFileList(store, scheduledBackupRootName, session.key)
	if err != nil {
		return err
	}
	dropServiceFileEntries(held)
	root := session.files()
	changed := false
	defer func() {
		if changed {
			err = errors.Join(err, session.saveApplied())
		}
	}()
	for path, entry := range held {
		if session.applied[path] != entry.SHA256 {
			coming.files.Add(1)
			coming.bytes.Add(entry.Bytes)
		}
	}
	for path, entry := range held {
		if session.applied[path] == entry.SHA256 {
			continue
		}
		content, err := session.key.reader(store, scheduledBackupBlobStorePath(scheduledBackupRootName, session.key.blobName(entry.SHA256)))
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(path))
		partial := target + ".partial"
		_ = os.Remove(partial)
		err = os.MkdirAll(filepath.Dir(target), 0o700)
		if err == nil {
			err = restoreScheduledBackupFile(comingReader{content, coming}, partial, entry)
		}
		content.Close()
		if err == nil {
			err = os.Rename(partial, target)
		}
		if err != nil {
			_ = os.Remove(partial)
			return err
		}
		session.applied[path] = entry.SHA256
		coming.files.Add(-1)
		changed = true
	}
	for path := range session.applied {
		if _, ok := held[path]; !ok {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(path)))
			delete(session.applied, path)
			changed = true
		}
	}
	return nil
}
