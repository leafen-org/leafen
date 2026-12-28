package litestream

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Leafen's addition to Litestream: L0 files are made again as soon as they can
// be.
//
// Upstream tries again after a wait twice as long as the one before, up to five
// minutes: a disk that had room again, or a folder that could be written to
// again, had the changes that waited go out only minutes later. Trying sooner
// costs what is written until the disk is full once more, for a large change
// each time. So the wait is ended early once a small file can be made where the
// L0 files are, and the disk has room for all that waits.

const (
	// stageLookEvery is how often it is looked at, and stageProbeSize how much
	// is written for it.
	stageLookEvery = 2 * time.Second
	stageProbeSize = 64 << 10
	stageProbeName = "probe"
)

// stageWait is a monitor's waiting after a file couldn't be made.
type stageWait struct {
	cause error
	// early counts the waits ended early in a row that ended in failure again:
	// the first look comes later after each.
	early uint
}

// wait waits a backoff out, or until what kept a file from being made is gone;
// false once the database closes.
func (waiting *stageWait) wait(db *DB, backoff time.Duration) bool {
	over := time.NewTimer(backoff)
	defer over.Stop()
	if !db.stageFailed(waiting.cause) {
		select {
		case <-db.ctx.Done():
			return false
		case <-over.C:
			return true
		}
	}
	look := time.NewTimer(stageLookEvery << min(waiting.early, 8))
	defer look.Stop()
	for {
		select {
		case <-db.ctx.Done():
			return false
		case <-over.C:
			return true
		case <-look.C:
			if db.stages(isDiskFullError(waiting.cause)) {
				waiting.early++
				db.staging.note(nil)
				return true
			}
			look.Reset(stageLookEvery)
		}
	}
}

// failed notes why a sync failed, nil once one didn't.
func (waiting *stageWait) failed(db *DB, err error) {
	if waiting.cause = err; err == nil {
		waiting.early = 0
	}
	if !db.stageFailed(err) {
		err = nil
	}
	db.staging.note(err)
}

// stageFailure is why no file can be made now.
type stageFailure struct {
	mu  sync.Mutex
	err error
}

func (failure *stageFailure) note(err error) {
	failure.mu.Lock()
	defer failure.mu.Unlock()
	failure.err = err
}

// StageError is why the changes that wait can't be put in a file, as the last
// try found, ErrDiskFull for a full disk; nil where they can, or it is gone.
func (db *DB) StageError() error {
	db.staging.mu.Lock()
	defer db.staging.mu.Unlock()
	if err := db.staging.err; isDiskFullError(err) && !errors.Is(err, ErrDiskFull) {
		return fmt.Errorf("%w: %w", ErrDiskFull, err)
	}
	return db.staging.err
}

// stageFailed is whether a sync failed at making its file, or for a full disk.
func (db *DB) stageFailed(err error) bool {
	var path *fs.PathError
	return isDiskFullError(err) || errors.As(err, &path) && strings.HasPrefix(path.Path, db.metaPath)
}

// stages is whether a file can be made now: a small one is, and after a full
// disk there is room for all that waits.
func (db *DB) stages(full bool) bool {
	if full {
		free, known := uint64(0), false
		if db.DiskFree != nil {
			free, known = db.DiskFree(db.metaPath)
		}
		if !known || free < db.stageNeeds() {
			return false
		}
	}
	folder := db.LTXLevelDir(0)
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return false
	}
	path := filepath.Join(folder, stageProbeName)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return false
	}
	_, writeErr := file.Write(make([]byte, stageProbeSize))
	return errors.Join(writeErr, file.Close(), os.Remove(path)) == nil
}

// stageNeeds is how large the next file may get: what the WAL has that no file
// does, or the whole database.
func (db *DB) stageNeeds() uint64 {
	needs := uint64(stageProbeSize)
	ctx, cancel := context.WithTimeout(db.ctx, stageLookEvery)
	defer cancel()
	state, err := db.LogState(ctx)
	if err == nil && state.Read.sameLog(state.End) {
		return needs + uint64(max(state.End.Offset-state.Read.Offset, 0))
	}
	if info, err := os.Stat(db.path); err == nil {
		needs += uint64(info.Size())
	}
	return needs
}
