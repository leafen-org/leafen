package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/storedfiles"
)

// The server that took over taking in what the one it replaced still holds
// alone (replica_left_behind.go), beside its own replica's sending, which
// then sends what came in like any file put in.

const (
	// How soon it looks at the place: while files are on their way, or a
	// takeover was lately and the other may be about to list some; else only
	// now and then, for one started again days later.
	replicaLeftTakeEvery  = 2 * time.Second
	replicaLeftTakeSoon   = 5 * time.Second
	replicaLeftTakeSeldom = time.Minute
	replicaLeftTakeLately = 10 * time.Minute
)

// filesLeft is the files this server's replica lacks, those it still waits
// for from the server it took over among them.
func (session *replicationSession) filesLeft(now time.Time) replicaFilesLeft {
	return session.files.sending.state(now).left.and(session.runner.leftBehind().replicaFilesLeft)
}

// replicaLeftTaker is one session's taking of the files left behind.
type replicaLeftTaker struct {
	session *replicationSession
	began   time.Time
	// lists are the lists read, by the server that wrote each.
	lists map[string]*replicaLeftTaking
}

// replicaLeftTaking is one server's list as it was read, and what of it this
// server still wants.
type replicaLeftTaking struct {
	modified time.Time
	bytes    int64
	wanted   *replicaLeftFiles
	// from is the first file still wanted, or before it.
	from  replicaLeftPlace
	asked bool
}

// replicaLeftCame is a wanted file whose content was at the place.
type replicaLeftCame struct {
	number  int
	file    replicaLeftFile
	content string
}

// takeLeftBehind takes files in until ctx ends, on a server that took a
// replica over.
func (session *replicationSession) takeLeftBehind(ctx context.Context) {
	app := session.runner.app
	taker := &replicaLeftTaker{session: session, began: time.Now(), lists: map[string]*replicaLeftTaking{}}
	defer taker.drop()
	for ctx.Err() == nil {
		pause := replicaLeftTakeSeldom
		// A defect in one turn is its failure; the next goes on (panic_guard.go).
		if err := guardedError(app, "files left behind", func() (err error) {
			pause, err = taker.turn(ctx)
			return err
		}); err != nil && ctx.Err() == nil {
			app.Logger().Warn("replica: couldn't take in the files the other server left; trying again", "error", err)
			pause = replicaLeftTakeSeldom
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
}

func (taker *replicaLeftTaker) turn(ctx context.Context) (time.Duration, error) {
	session := taker.session
	holder, err := loadReplicaHolder(session.runner.app.DataDir())
	if err != nil || len(holder.Succeeds) == 0 {
		return replicaLeftTakeSeldom, err
	}
	entries, err := session.store.List(replicaLeftFolder())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	var failure error
	left, waits, full := replicaServerLeft{}, false, false
	own := scheduledBackupWriterNamed(holder.Holder)
	for _, entry := range entries {
		// What this server was still sending as it took the replica back.
		if entry.Name == own || strings.HasPrefix(entry.Name, own+".") {
			err := session.guard(ctx)
			if err == nil {
				err = store404(session.store.RemoveAll(scheduledBackupStoreJoin(replicaLeftFolder(), entry.Name)))
			}
			failure = errors.Join(failure, err)
			continue
		}
		writer, ok := strings.CutSuffix(entry.Name, session.key.fileName(replicaLeftListSuffix))
		if entry.Dir || !ok || !slices.Contains(holder.Succeeds, writer) {
			continue
		}
		more, err := taker.take(ctx, writer, entry)
		wanted := &replicaLeftFiles{}
		if taking := taker.lists[writer]; taking != nil {
			wanted = taking.wanted
		}
		if failure = errors.Join(failure, err); err == nil && wanted.in == 0 {
			failure = errors.Join(failure, noteTakeoverFilesCame(session.runner.app, writer))
		}
		left.replicaFilesLeft, left.known = left.and(wanted.left), true
		waits, full = waits || wanted.in > 0, full || more
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	session.runner.setLeftBehind(left)
	failure = errors.Join(failure, taker.hearChangesLeft(ctx, entries))
	switch {
	case failure != nil:
		return 0, failure
	case full:
		// A turn that took its share leaves more there: the next takes it now.
		return 0, nil
	case waits:
		return replicaLeftTakeEvery, nil
	case time.Since(taker.began) < replicaLeftTakeLately:
		return replicaLeftTakeSoon, nil
	}
	return replicaLeftTakeSeldom, nil
}

func (taker *replicaLeftTaker) drop() {
	for _, taking := range taker.lists {
		taking.wanted.drop()
	}
	clear(taker.lists)
}

// read keeps what this server lacks of a list, as the list is read.
func (taker *replicaLeftTaker) read(ctx context.Context, entry scheduledBackupStoreEntry) (*replicaLeftTaking, error) {
	session := taker.session
	read := &replicaLeftTaking{modified: entry.Modified, bytes: entry.Size, wanted: &replicaLeftFiles{dataDir: session.runner.app.DataDir()}}
	found, err := readReplicaLeftList(session.store, session.key, scheduledBackupStoreJoin(replicaLeftFolder(), entry.Name), func(file replicaLeftFile) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		wants, err := taker.wants(ctx, file)
		if err == nil && wants {
			err = read.wanted.add(file)
		}
		return err
	})
	if err != nil || !found {
		read.wanted.drop()
		return nil, err
	}
	return read, nil
}

// take asks for what this server lacks of one server's list and takes in
// what of it is at the place, up to its share a turn, answering whether more of
// it waits there now.
func (taker *replicaLeftTaker) take(ctx context.Context, writer string, entry scheduledBackupStoreEntry) (more bool, err error) {
	session := taker.session
	taking := taker.lists[writer]
	if taking == nil || !taking.modified.Equal(entry.Modified) || taking.bytes != entry.Size {
		read, err := taker.read(ctx, entry)
		if err != nil || read == nil {
			return false, err
		}
		if taking != nil {
			taking.wanted.drop()
		}
		taking = read
		taker.lists[writer] = taking
	}
	came, unwanted := []replicaLeftCame{}, []string{}
	if taking.wanted.in > 0 {
		folder := scheduledBackupStoreJoin(replicaLeftFolder(), writer)
		contents, err := session.store.List(folder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		if came, unwanted, more, err = taker.bringThose(ctx, taking, folder, replicaLeftContents(contents)); err != nil {
			return false, err
		}
	}
	if len(came) == 0 && len(unwanted) == 0 && taking.asked {
		return more, nil
	}
	if err := session.guard(ctx); err != nil {
		return false, err
	}
	for _, one := range came {
		taking.wanted.takeOut(one.number, one.file)
		unwanted = append(unwanted, one.content)
	}
	// Said before the contents go, so none is sent again.
	if len(came) > 0 || !taking.asked {
		taking.asked = false
		if err := taking.wanted.putAt(session.store, session.key, replicaLeftListPath(session.key, writer, replicaLeftWantedSuffix)); err != nil {
			return false, err
		}
		taking.asked = true
	}
	for _, content := range unwanted {
		_ = session.store.RemoveAll(content)
	}
	return more, nil
}

// bringThose takes in the wanted files whose contents are there, in their
// order. They are sent in it, so the first of the list are looked at, until each
// content found its file; those that find none at its end — of one this server
// no longer wants, or sealed under a key the place no longer has — are unwanted,
// and go too, so they don't take the room of those that are.
func (taker *replicaLeftTaker) bringThose(ctx context.Context, taking *replicaLeftTaking, folder string, there map[string]string) (came []replicaLeftCame, unwanted []string, more bool, err error) {
	first, whole := true, true
	if len(there) == 0 {
		return nil, nil, false, nil
	}
	err = taking.wanted.each(taking.from, func(at replicaLeftPlace, file replicaLeftFile) (bool, error) {
		if first {
			taking.from, first = at, false
		}
		// Once the session ends, or this turn has taken its share, the rest
		// waits for the next, at once.
		if len(there) == 0 || ctx.Err() != nil || len(came) == replicaLeftTakeMost {
			whole, more = false, len(there) > 0
			return false, nil
		}
		start := replicaLeftContentStart(taker.session.key, file.Path)
		name := there[start]
		if name == "" {
			return true, nil
		}
		delete(there, start)
		// One whose record went meanwhile is let go of.
		wants, err := taker.wants(ctx, file)
		if err == nil && wants {
			err = taker.bring(ctx, scheduledBackupStoreJoin(folder, name), name, file)
		}
		if err != nil {
			return false, fmt.Errorf("taking in %s: %w", file.Path, err)
		}
		came = append(came, replicaLeftCame{at.number, file, scheduledBackupStoreJoin(folder, name)})
		return true, nil
	})
	if err != nil {
		return nil, nil, false, err
	}
	if whole {
		for _, name := range there {
			unwanted = append(unwanted, scheduledBackupStoreJoin(folder, name))
		}
	}
	return came, unwanted, more, nil
}

// wants is whether this server lacks a file its records name.
func (taker *replicaLeftTaker) wants(ctx context.Context, file replicaLeftFile) (bool, error) {
	app := taker.session.runner.app
	if file.Bytes < 0 || !replicaLeftPathTaken(file.Path) {
		return false, nil
	}
	if _, err := os.Lstat(filepath.Join(app.DataDir(), filepath.FromSlash(file.Path))); !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	return storedFileNamed(ctx, app, strings.TrimPrefix(file.Path, core.LocalStorageDirName+"/"))
}

// bring puts a content where its file goes, whole and checked, unless one is
// there by now. One that isn't what its name says goes, for the other server
// to send again.
func (taker *replicaLeftTaker) bring(ctx context.Context, content, name string, file replicaLeftFile) error {
	session := taker.session
	source, err := session.key.reader(session.store, content)
	if err != nil {
		return err
	}
	defer source.Close()
	return putStoredFileBack(session.runner.app, file.Path, file.Bytes, func(output io.Writer) error {
		hash := sha256.New()
		if _, err := io.Copy(io.MultiWriter(output, hash), readerUntil(ctx)(source)); err != nil {
			return err
		}
		if name != replicaLeftContentName(session.key, file.Path, hex.EncodeToString(hash.Sum(nil))) {
			return errors.Join(errors.New("what came isn't the file it was sent as"), session.store.RemoveAll(content))
		}
		return nil
	})
}

// storedFileNamed is whether this server's records name a file of the
// large-file folder: a record's own file, an installed app's, or one of a
// service's area. What the store keeps beside a file goes as its file does.
func storedFileNamed(ctx context.Context, app core.App, key string) (bool, error) {
	key = strings.TrimSuffix(key, storedFileAttributesSuffix)
	parts := strings.Split(key, "/")
	switch {
	case strings.HasPrefix(key, appPackageFileStorePrefix):
		var rows int
		err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_app_package_files}} WHERE [[sha256]] = {:digest}`).
			Bind(dbx.Params{"digest": strings.TrimPrefix(key, appPackageFileStorePrefix)}).Row(&rows)
		return rows > 0, err
	case len(parts) > 2 && parts[0] == storedfiles.ServicesFolder:
		area, ok := storedfiles.Lookup(parts[1])
		if !ok {
			return false, nil
		}
		return area.Held(ctx, strings.Join(parts[2:], "/"))
	case len(parts) == 3:
		record, err := app.FindRecordById(parts[0], parts[1])
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return record.FindFileFieldByFile(parts[2]) != nil, nil
	}
	return false, nil
}
