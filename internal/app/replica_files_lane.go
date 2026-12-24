package app

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"
)

// The files that take long — people's large ones and the apps', on a new
// server some hundred and fifty megabytes — go one after another on a lane
// of their own, beside the files' rounds (replica_files_send.go). The lane
// puts contents in the place; the round after writes them into the list. A
// file that fails leaves the lane resting ten times as long as it took, at
// most five minutes, so one the place never takes doesn't keep it at work.

const replicaLaneRestMax = 5 * time.Minute

type replicaFilesLane struct {
	mu      sync.Mutex
	waiting []replicaFile
	going   string
	sent    []replicaFileSent
	// notAsFound is a file that was gone or had changed when it was read.
	notAsFound bool
	// failure is why the last file that failed did, until one goes.
	failure    error
	failedPath string
	restUntil  time.Time
	running    bool
	runs       sync.WaitGroup
}

// give has the lane send these from now on, in this order, but the one on
// its way and those there already.
func (lane *replicaFilesLane) give(files []replicaFile) {
	lane.mu.Lock()
	defer lane.mu.Unlock()
	lane.waiting = slices.DeleteFunc(slices.Clone(files), func(file replicaFile) bool {
		return file.path == lane.going || slices.ContainsFunc(lane.sent, func(sent replicaFileSent) bool { return sent.path == file.path })
	})
	if len(lane.waiting) == 0 && lane.going == "" {
		lane.failure = nil
	}
}

// goFirst has the lane send these before the others that wait.
func (lane *replicaFilesLane) goFirst(files []replicaFile) {
	lane.mu.Lock()
	waiting := slices.DeleteFunc(slices.Clone(lane.waiting), func(file replicaFile) bool {
		return slices.ContainsFunc(files, func(first replicaFile) bool { return first.path == file.path })
	})
	lane.mu.Unlock()
	lane.give(append(slices.Clone(files), waiting...))
}

// idle is whether the lane has nothing to send.
func (lane *replicaFilesLane) idle() bool {
	lane.mu.Lock()
	defer lane.mu.Unlock()
	return len(lane.waiting) == 0 && lane.going == ""
}

// tryNow ends the lane's rest, as its place answers again: what failed
// failed for the place, and is on its way anew.
func (lane *replicaFilesLane) tryNow() {
	lane.mu.Lock()
	defer lane.mu.Unlock()
	lane.restUntil, lane.failure = time.Time{}, nil
}

func (lane *replicaFilesLane) err() error {
	lane.mu.Lock()
	defer lane.mu.Unlock()
	return lane.failure
}

// fromLane takes what the lane has put in the place since it was last asked.
func (sync *replicaFileSync) fromLane() []replicaFileSent {
	lane := &sync.sending.lane
	lane.mu.Lock()
	defer lane.mu.Unlock()
	sent := lane.sent
	lane.sent = nil
	if lane.notAsFound {
		lane.notAsFound = false
		sync.sending.rest = min(sync.sending.rest, replicaFilesEvery)
	}
	if lane.failedPath != "" {
		sync.sending.failed[lane.failedPath] = true
		lane.failedPath = ""
	}
	return sent
}

// startLane starts the lane where files wait for it and it isn't going.
func (sync *replicaFileSync) startLane(ctx context.Context) {
	lane := &sync.sending.lane
	lane.mu.Lock()
	defer lane.mu.Unlock()
	if lane.running || len(lane.waiting) == 0 || time.Now().Before(lane.restUntil) {
		return
	}
	lane.running = true
	lane.runs.Add(1)
	go sync.runLane(ctx)
}

func (sync *replicaFileSync) runLane(ctx context.Context) {
	lane := &sync.sending.lane
	defer lane.runs.Done()
	// What went is listed at once, not at the next round.
	defer sync.sending.comeNow()
	for {
		lane.mu.Lock()
		if lane.going = ""; len(lane.waiting) == 0 || ctx.Err() != nil {
			lane.running = false
			lane.mu.Unlock()
			return
		}
		file := lane.waiting[0]
		lane.waiting = lane.waiting[1:]
		lane.going = file.path
		lane.mu.Unlock()
		began := time.Now()
		var sent replicaFileSent
		// A defect in sending one is its error (panic_guard.go).
		err := guardedError(sync.app, "replica long files", func() (err error) {
			sent, err = sync.put(ctx, file)
			return err
		})
		lane.mu.Lock()
		switch {
		case err == nil:
			lane.sent, lane.failure = append(lane.sent, sent), nil
		case replicaFileNotAsFound(err):
			lane.notAsFound = true
		case ctx.Err() == nil:
			lane.failure, lane.failedPath = fmt.Errorf("sending %s: %w", file.path, err), file.path
			lane.restUntil = time.Now().Add(max(replicaFilesRetry, min(10*time.Since(began), replicaLaneRestMax)))
			lane.waiting = append(lane.waiting, file)
			lane.going, lane.running = "", false
			lane.mu.Unlock()
			return
		}
		lane.mu.Unlock()
	}
}
