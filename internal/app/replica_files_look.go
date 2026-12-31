package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/storedfiles"
)

// What the replica lacks of the data folder: the folder is gone through now
// and then, each file's size and time against what was sent, and what is
// found is put in the order it goes.
//
// A file leaves the replica once someone deleted it, never because it is
// gone: where the disk the files were on went away and left an empty folder,
// the folder reads as all of them deleted, and the replica let go of every
// copy just as the originals went. So a file a record names still stays on
// the list, and where most of a folder's files went (stored_files_away.go)
// the look fails: nothing is sent or taken off the list, administrators hear
// of it as of any failure of the replica, and once the files are back it goes
// on as it was.

const (
	// replicaFilesEvery is how soon the folder is gone through again. Where
	// that takes long it rests ten times as long as it took, so it goes on
	// for at most a tenth of the time — only the going through counts, never
	// the sending —, but replicaFilesRest at most: past that minute
	// administrators hear of a replica that stays behind, and a file mustn't
	// wait longer than that just to be found. A folder gone through in under
	// six seconds never meets it.
	replicaFilesEvery = time.Second
	replicaFilesRest  = time.Minute
	// replicaFileQuickBytes is the largest file that goes in the files' own
	// turn: a few seconds on a slow line. A larger one takes long, and goes
	// beside the others (replica_files_lane.go).
	replicaFileQuickBytes = 4 << 20
	// replicaFileMissingAsked is how long a file that went while a record
	// names it is kept before the record is asked again.
	replicaFileMissingAsked = time.Minute
)

// replicaFile is a file of the data folder the replica lacks as it is now.
type replicaFile struct {
	// path is its place in the data folder, with slashes.
	path     string
	bytes    int64
	modified time.Time
}

// look goes through the data folder, leaving what the replica lacks in the
// order it goes: quick and long, and the paths whose files are gone.
func (sync *replicaFileSync) look(ctx context.Context) error {
	sending := &sync.sending
	began := time.Now()
	// A replica that starts sends what is there: what went before isn't on
	// its list to be missed.
	if !sending.looked {
		if err := requireStoredFiles(ctx, sync.app); err != nil {
			return err
		}
	}
	found := sending.finds(began, toldBuiltinAppFiles(sync.app))
	// Files put in meanwhile don't wait for a large folder to be gone through.
	if err := sync.walkBetween(ctx, found.add, func() { sync.sendCame(ctx) }); err != nil {
		return err
	}
	removed, lost, more, err := sync.deleted(ctx)
	if err == nil {
		err = sync.askLost(ctx)
	}
	if err != nil {
		return err
	}
	quick, long := found.files()
	waits := make(map[string]replicaFileWait, len(quick)+len(long)+len(removed)+len(lost))
	for _, files := range [][]replicaFile{quick, long} {
		for _, file := range files {
			wait, first := found.wait(file)
			waits[file.path], more = wait, more || first
		}
	}
	for _, paths := range [][]string{removed, lost} {
		for _, path := range paths {
			waits[path] = replicaFileWait{since: began}
		}
	}
	for path := range sending.failed {
		if _, waiting := waits[path]; !waiting && found.beyond.files() == 0 {
			delete(sending.failed, path)
		}
	}
	sending.waits, sending.beyond = waits, found.beyond
	sending.quick, sending.long, sending.removed, sending.lost = quick, long, removed, lost
	if !sending.looked {
		sending.firstLook = began
	}
	sending.lookedAt, sending.looked = began, true
	// One that finds something new looks again soon, as more is often on its way.
	sending.rest = replicaFilesEvery
	if !more {
		sending.rest = max(replicaFilesEvery, min(10*time.Since(began), replicaFilesRest))
	}
	sending.restFrom = time.Now()
	return nil
}

// deleted are the paths on the list whose files are gone and no record names
// any more, in order, and whether there are more than are taken at once; a
// file a record names still is kept and brought back (replica_files_back.go),
// or lost where the place lacks its content too (replica_files_lost.go), and
// most of a folder's gone is an error.
func (sync *replicaFileSync) deleted(ctx context.Context) (deleted, lost []string, more bool, err error) {
	now, asks := time.Now(), false
	// What turned out not to be at the place is asked about at once.
	for _, path := range sync.back.told() {
		delete(sync.missing, replicaFileMarkOf(path))
	}
	for mark, asked := range sync.missing {
		if !sync.sent.misses(mark) {
			delete(sync.missing, mark)
			continue
		}
		asks = asks || now.Sub(asked) >= replicaFileMissingAsked
	}
	// The paths are read only where some are to be asked about.
	if sync.sent.lost() == len(sync.missing) && !asks {
		return nil, nil, false, nil
	}
	dataRoot, err := filepath.Abs(sync.app.DataDir())
	if err != nil {
		return nil, nil, false, err
	}
	// The files of a service halfway through its restore stay on the list as they were (service_restored_halfway.go).
	waiting := servicePathsWaiting(dataRoot)
	gone, states := []string{}, map[string]replicaFileState{}
	if err := sync.sent.each(ctx, func(path string, state replicaFileState) error {
		mark := replicaFileMarkOf(path)
		if !sync.sent.misses(mark) || now.Sub(sync.missing[mark]) < replicaFileMissingAsked || waiting(path) {
			return nil
		}
		if more = len(gone) == replicaFilesHeldMost; more {
			return fs.SkipAll
		}
		gone = append(gone, path)
		states[path] = state
		return nil
	}); err != nil && !errors.Is(err, fs.SkipAll) {
		return nil, nil, false, err
	}
	if len(gone) == 0 {
		return nil, nil, false, nil
	}
	slices.Sort(gone)
	if err := requireStoredFiles(ctx, sync.app, gone...); err != nil {
		return nil, nil, false, err
	}
	kept, back := []string{}, []scheduledBackupEntry{}
	for _, path := range gone {
		if err := ctx.Err(); err != nil {
			return nil, nil, false, err
		}
		// A record that can't be asked, its service under maintenance, keeps
		// the file.
		mark, state := replicaFileMarkOf(path), states[path]
		// An import's file goes once its import is done with it. The replica
		// may not have heard of that yet, and keeps it for a while.
		if importFilePath(path) && sync.missing[mark].IsZero() {
			sync.missing[mark] = now
			continue
		}
		if named, err := sync.named(ctx, path); named && err == nil && sync.back.proved(path, state.SHA256) {
			delete(sync.missing, mark)
			lost = append(lost, path)
			continue
		} else if named || err != nil {
			// Missing for a minute, or not at the place either as it seems, it
			// is brought back, or found lost.
			if seen := !sync.missing[mark].IsZero(); err == nil && (seen || sync.sent.lacks(mark)) {
				back = append(back, scheduledBackupEntry{Path: path, SHA256: state.SHA256, Bytes: state.Bytes})
			} else if !seen {
				kept = append(kept, path)
			}
			sync.missing[mark] = now
			continue
		}
		delete(sync.missing, mark)
		deleted = append(deleted, path)
	}
	if len(kept) > 0 {
		sync.app.Logger().Warn("replica: files Leafen's records name aren't in the data folder; the replica keeps its copies of them",
			"files", len(kept), "first", kept[0])
	}
	sync.bringBack(ctx, back)
	return deleted, lost, more, nil
}

// named is whether a record names the file at a path still.
func (sync *replicaFileSync) named(ctx context.Context, path string) (bool, error) {
	key, stored := strings.CutPrefix(path, storedfiles.Folder+"/")
	if !stored {
		return false, nil
	}
	return storedFileNamed(ctx, sync.app, key)
}

// walk goes through the files of the data folder the replica keeps, handing
// over those whose size or time isn't what was sent.
func (sync *replicaFileSync) walk(ctx context.Context, lacks func(replicaFile)) error {
	return sync.walkBetween(ctx, lacks, nil)
}

// walkBetween is walk, with between called before each file.
func (sync *replicaFileSync) walkBetween(ctx context.Context, lacks func(replicaFile), between func()) error {
	dataRoot, err := filepath.Abs(sync.app.DataDir())
	if err != nil {
		return err
	}
	waiting := servicePathsWaiting(dataRoot)
	sync.sent.begins()
	return walkScheduledBackupFiles(ctx, sync.app, dataRoot, func(_, key string, entry fs.DirEntry) error {
		if between != nil {
			between()
		}
		if waiting(key) {
			sync.sent.find(key, 0, 0)
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			// A file gone while the folder is read is gone.
			return nil
		}
		if err != nil {
			return err
		}
		if !sync.sent.find(key, info.Size(), info.ModTime().UnixNano()) {
			lacks(replicaFile{path: key, bytes: info.Size(), modified: info.ModTime()})
		}
		return nil
	})
}
