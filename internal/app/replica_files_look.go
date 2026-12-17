package app

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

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
	present, changed, err := sync.walk(ctx)
	if err != nil {
		return err
	}
	removed, err := sync.deleted(ctx, present)
	if err != nil {
		return err
	}
	// Since when each waits: found before, since then; else since it was put
	// in, which the look before would have found, had it been earlier.
	leafens := builtinAppFilesAmong(sync.app, changed)
	waits, found := make(map[string]replicaFileWait, len(changed)), false
	for _, file := range changed {
		wait, waiting := sending.waits[file.path]
		since := wait.since
		if !waiting {
			found, since = true, file.modified
			if since.Before(sending.lookedAt) {
				since = sending.lookedAt
			}
			if since.After(began) {
				since = began
			}
		}
		waits[file.path] = replicaFileWait{since: since, bytes: file.bytes, left: !leafens[file.path] && replicaLeftPathTaken(file.path)}
	}
	sending.removed = removed
	for _, path := range removed {
		waits[path] = replicaFileWait{since: began}
	}
	for path := range sending.failed {
		if _, waiting := waits[path]; !waiting {
			delete(sending.failed, path)
		}
	}
	sending.waits = waits
	sending.quick, sending.long = sending.order(changed)
	sending.lookedAt, sending.looked = began, true
	// One that finds something new looks again soon, as more is often on its way.
	sending.rest = replicaFilesEvery
	if !found {
		sending.rest = max(replicaFilesEvery, min(10*time.Since(began), replicaFilesRest))
	}
	sending.restFrom = time.Now()
	return nil
}

// deleted are the paths on the list whose files are gone and no record names
// any more, in order; a file a record names still is kept, and most of a
// folder's gone is an error.
func (sync *replicaFileSync) deleted(ctx context.Context, present map[string]bool) ([]string, error) {
	gone, now := []string{}, time.Now()
	for path := range sync.missing {
		if _, listed := sync.known[path]; present[path] || !listed {
			delete(sync.missing, path)
		}
	}
	for path := range sync.known {
		if !present[path] && now.Sub(sync.missing[path]) >= replicaFileMissingAsked {
			gone = append(gone, path)
		}
	}
	if len(gone) == 0 {
		return nil, nil
	}
	if err := requireStoredFiles(ctx, sync.app, gone...); err != nil {
		return nil, err
	}
	slices.Sort(gone)
	deleted, kept := []string{}, []string{}
	for _, path := range gone {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// A record that can't be asked, its service under maintenance, keeps
		// the file.
		if named, err := sync.named(ctx, path); named || err != nil {
			if sync.missing[path].IsZero() {
				kept = append(kept, path)
			}
			sync.missing[path] = now
			continue
		}
		delete(sync.missing, path)
		deleted = append(deleted, path)
	}
	if len(kept) > 0 {
		sync.app.Logger().Warn("replica: files Leafen's records name aren't in the data folder; the replica keeps its copies of them",
			"files", len(kept), "first", kept[0])
	}
	return deleted, nil
}

// named is whether a record names the file at a path still.
func (sync *replicaFileSync) named(ctx context.Context, path string) (bool, error) {
	key, stored := strings.CutPrefix(path, storedfiles.Folder+"/")
	if !stored {
		return false, nil
	}
	return storedFileNamed(ctx, sync.app, key)
}

// walk is every path of the data folder the replica keeps, and the files
// whose size or time isn't what was sent.
func (sync *replicaFileSync) walk(ctx context.Context) (map[string]bool, []replicaFile, error) {
	dataRoot, err := filepath.Abs(sync.app.DataDir())
	if err != nil {
		return nil, nil, err
	}
	present, changed := map[string]bool{}, []replicaFile{}
	// The files of a service halfway through its restore stay on the list as they were (service_restored_halfway.go).
	waiting := servicePathsWaiting(dataRoot)
	for path := range sync.known {
		if waiting(path) {
			present[path] = true
		}
	}
	err = walkScheduledBackupFiles(ctx, dataRoot, func(_, key string, entry fs.DirEntry) error {
		if waiting(key) {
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
		present[key] = true
		if known, ok := sync.known[key]; !ok || known.Bytes != info.Size() || known.ModifiedNS != info.ModTime().UnixNano() {
			changed = append(changed, replicaFile{path: key, bytes: info.Size(), modified: info.ModTime()})
		}
		return nil
	})
	return present, changed, err
}

// order puts files in the order they go, the quick ones apart from those
// that take long: the server's own few files first — its secrets and keys,
// without which nothing restored opens —, then what people put in, the
// newest first, as that is nowhere else yet, then their larger files, the
// smaller first, then the apps' files, which can be installed again, and
// last what an upload has brought so far, gone once its file is whole. One
// that failed goes after the others, so it never holds them up.
func (sending *replicaFilesSending) order(files []replicaFile) (quick, long []replicaFile) {
	for _, file := range files {
		if replicaFileRank(file) <= replicaRankPerson {
			quick = append(quick, file)
		} else {
			long = append(long, file)
		}
	}
	for _, some := range [][]replicaFile{quick, long} {
		slices.SortFunc(some, func(left, right replicaFile) int {
			rank := replicaFileRank(left)
			order := cmp.Or(compareFalseFirst(sending.failed[left.path], sending.failed[right.path]), cmp.Compare(rank, replicaFileRank(right)))
			if order == 0 && rank == replicaRankPerson {
				order = right.modified.Compare(left.modified)
			}
			return cmp.Or(order, cmp.Compare(left.bytes, right.bytes), cmp.Compare(left.path, right.path))
		})
	}
	return quick, long
}

const (
	replicaRankServer = iota
	replicaRankPerson
	replicaRankPersonLong
	replicaRankApp
	replicaRankUnfinished
)

// replicaFileWriting is the name of a file the storage is still writing.
var replicaFileWriting = regexp.MustCompile(`\.[0-9a-f]{14,16}\.tmp$`)

func replicaFileRank(file replicaFile) int {
	stored, inStorage := strings.CutPrefix(file.path, core.LocalStorageDirName+"/")
	switch {
	case strings.HasPrefix(stored, productFileUploadStoragePrefix), inStorage && replicaFileWriting.MatchString(stored):
		return replicaRankUnfinished
	case strings.HasPrefix(stored, appPackageFileStorePrefix):
		return replicaRankApp
	case file.bytes > replicaFileQuickBytes:
		return replicaRankPersonLong
	case !inStorage:
		return replicaRankServer
	}
	return replicaRankPerson
}

func compareFalseFirst(left, right bool) int {
	switch {
	case left == right:
		return 0
	case right:
		return -1
	}
	return 1
}
