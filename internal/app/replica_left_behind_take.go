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
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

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
	wanted   []replicaLeftFile
	asked    bool
	// starts are the wanted files' contents' name starts, each worked out
	// once: under backup protection it takes a keyed hash.
	starts map[string]string
}

// start is the start of the name of a wanted file's content.
func (taking *replicaLeftTaking) start(key *scheduledBackupKey, path string) string {
	start, ok := taking.starts[path]
	if !ok {
		if taking.starts == nil {
			taking.starts = map[string]string{}
		}
		start = replicaLeftContentStart(key, path)
		taking.starts[path] = start
	}
	return start
}

// takeLeftBehind takes files in until ctx ends, on a server that took a
// replica over.
func (session *replicationSession) takeLeftBehind(ctx context.Context) {
	app := session.runner.app
	taker := &replicaLeftTaker{session: session, began: time.Now(), lists: map[string]*replicaLeftTaking{}}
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
		wanted, more, err := taker.take(ctx, writer, entry)
		if failure = errors.Join(failure, err); err == nil && len(wanted) == 0 {
			failure = errors.Join(failure, noteTakeoverFilesCame(session.runner.app, writer))
		}
		left.replicaFilesLeft, left.known = left.and(replicaLeftTotal(wanted)), true
		waits, full = waits || len(wanted) > 0, full || more
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	session.runner.setLeftBehind(left)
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

// take asks for what this server lacks of one server's list and takes in
// what of it is at the place, up to its share a turn, answering what is
// still to come and whether more of it waits there now.
func (taker *replicaLeftTaker) take(ctx context.Context, writer string, entry scheduledBackupStoreEntry) ([]replicaLeftFile, bool, error) {
	session := taker.session
	taking := taker.lists[writer]
	if taking == nil || !taking.modified.Equal(entry.Modified) || taking.bytes != entry.Size {
		read := &replicaLeftTaking{modified: entry.Modified, bytes: entry.Size}
		// Kept as the list is read: only those this server lacks.
		found, err := readReplicaLeftList(session.store, session.key, scheduledBackupStoreJoin(replicaLeftFolder(), entry.Name), func(file replicaLeftFile) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			wants, err := taker.wants(ctx, file)
			if err == nil && wants {
				read.wanted = append(read.wanted, file)
			}
			return err
		})
		if err != nil || !found {
			return nil, false, err
		}
		taking = read
		taker.lists[writer] = taking
	}
	came, unwanted, more := []string{}, []string{}, false
	if len(taking.wanted) > 0 {
		folder := scheduledBackupStoreJoin(replicaLeftFolder(), writer)
		contents, err := session.store.List(folder)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return taking.wanted, false, err
		}
		there, still := replicaLeftContents(contents), []replicaLeftFile{}
		for _, file := range taking.wanted {
			start := taking.start(session.key, file.Path)
			name := there[start]
			delete(there, start)
			// Once the session ends, or this turn has taken its share, the
			// rest waits for the next, at once.
			if name == "" || ctx.Err() != nil || len(came) == replicaLeftTakeMost {
				more = more || (name != "" && len(came) == replicaLeftTakeMost)
				still = append(still, file)
				continue
			}
			// One whose record went meanwhile is let go of.
			wants, err := taker.wants(ctx, file)
			if err == nil && wants {
				err = taker.bring(ctx, scheduledBackupStoreJoin(folder, name), name, file)
			}
			if err != nil {
				return taking.wanted, false, fmt.Errorf("taking in %s: %w", file.Path, err)
			}
			came = append(came, scheduledBackupStoreJoin(folder, name))
		}
		taking.wanted = still
		// Those no file it waits for goes by — of one it no longer wants, or
		// sealed under a key the place no longer has — go too, so they don't
		// take the room of those that are.
		for _, name := range there {
			unwanted = append(unwanted, scheduledBackupStoreJoin(folder, name))
		}
	}
	if len(came) == 0 && len(unwanted) == 0 && taking.asked {
		return taking.wanted, more, nil
	}
	if err := session.guard(ctx); err != nil {
		return taking.wanted, false, err
	}
	// Said before the contents go, so none is sent again.
	if len(came) > 0 || !taking.asked {
		if err := writeReplicaLeftList(session.store, session.key, replicaLeftListPath(session.key, writer, replicaLeftWantedSuffix), taking.wanted); err != nil {
			return taking.wanted, false, err
		}
		taking.asked = true
	}
	for _, content := range append(came, unwanted...) {
		_ = session.store.RemoveAll(content)
	}
	return taking.wanted, more, nil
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
	app := session.runner.app
	if err := requireStoredFileRoom(app, file.Bytes); err != nil {
		return err
	}
	source, err := session.key.reader(session.store, content)
	if err != nil {
		return err
	}
	defer source.Close()
	target := filepath.Join(app.DataDir(), filepath.FromSlash(file.Path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	// Named as the storage names a file it is still writing (replicaFileWriting).
	partial := fmt.Sprintf("%s.%s.tmp", target, security.RandomStringWithAlphabet(16, "0123456789abcdef"))
	defer os.Remove(partial)
	output, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(output, hash), readerUntil(ctx)(source))
	if err := errors.Join(copyErr, output.Sync(), output.Close()); err != nil {
		return err
	}
	if name != replicaLeftContentName(session.key, file.Path, hex.EncodeToString(hash.Sum(nil))) {
		return errors.Join(errors.New("what came isn't the file it was sent as"), session.store.RemoveAll(content))
	}
	if _, err := os.Lstat(target); err == nil {
		return nil
	}
	return os.Rename(partial, target)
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
