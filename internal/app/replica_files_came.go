package app

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/storedfiles"
)

// A file someone puts in is known the moment its bytes are kept, while the
// look that would find it goes through the whole data folder, now and then: of
// half a million files one put in reached the replica up to three minutes
// later, and was lost with the server until then. So the replica is told of
// each, and sends it at once, between the files of a look under way too. A
// look finds the rest, and any that didn't go.

// replicaFilesCameMost is how many such files wait at once: past that the next
// look finds them.
const replicaFilesCameMost = 1024

// replicaFilesCame are the places of files just put in.
type replicaFilesCame struct {
	mu    sync.Mutex
	paths []string
	any   atomic.Bool
}

func (came *replicaFilesCame) add(path string) {
	came.mu.Lock()
	defer came.mu.Unlock()
	if len(came.paths) < replicaFilesCameMost {
		came.paths = append(came.paths, path)
		came.any.Store(true)
	}
}

// next takes the one that came first, "" for none.
func (came *replicaFilesCame) next() string {
	if !came.any.Load() {
		return ""
	}
	came.mu.Lock()
	defer came.mu.Unlock()
	path := came.paths[0]
	came.paths = came.paths[1:]
	came.any.Store(len(came.paths) > 0)
	return path
}

// registerReplicaFilesCame tells the replica of each file of the documents as
// its record is saved, whichever way it comes; a service's as its bytes are
// written (storedFilesBackend).
func registerReplicaFilesCame(app core.App) {
	app.OnRecordAfterCreateSuccess(filesCollection).BindFunc(func(event *core.RecordEvent) error {
		if blob := event.Record.GetString("blob"); blob != "" {
			tellReplicaFileCame(event.App, event.Record.BaseFilesPath()+"/"+blob)
		}
		return event.Next()
	})
}

// tellReplicaFileCame tells the replica, where one goes, of a file kept in the
// large-file folder under a key.
func tellReplicaFileCame(app core.App, key string) {
	tellReplicaCame(app, storedfiles.Folder+"/"+key)
}

// tellReplicaCame tells it of a file just put in, by its place in the data folder.
func tellReplicaCame(app core.App, path string) {
	runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner)
	if !ok {
		return
	}
	if sending := runner.sending.Load(); sending != nil {
		sending.came.add(path)
		sending.comeNow()
	}
}

// sendCame sends the files that came, for a moment: a large one goes on the
// lane, and one that fails is found at the next look.
func (sync *replicaFileSync) sendCame(ctx context.Context) {
	sending := &sync.sending
	// A replica that starts sends all there is, the newest first.
	if !sending.came.any.Load() || !sending.looked && len(sync.sent.held) == 0 || sync.guard(ctx) != nil {
		return
	}
	sent, long := []replicaFileSent{}, []replicaFile{}
	for began := time.Now(); time.Since(began) < replicaFilesEvery && ctx.Err() == nil; {
		key := sending.came.next()
		if key == "" {
			break
		}
		for _, path := range []string{key, key + storedFileAttributesSuffix} {
			info, err := os.Lstat(filepath.Join(sync.app.DataDir(), filepath.FromSlash(path)))
			if err != nil || !info.Mode().IsRegular() || sync.sent.find(path, info.Size(), info.ModTime().UnixNano()) {
				continue
			}
			file := replicaFile{path: path, bytes: info.Size(), modified: info.ModTime()}
			if replicaFileRank(file) > replicaRankPerson {
				long = append(long, file)
			} else if one, err := sync.put(ctx, file); err == nil {
				sent = append(sent, one)
			}
		}
	}
	if len(long) > 0 {
		sending.lane.goFirst(long)
		sync.startLane(ctx)
	}
	if err := sync.list(ctx, sent); err != nil && ctx.Err() == nil {
		// It has the folder looked through at once, whose round says why.
		sync.app.Logger().Warn("replica: couldn't list files just put in", "error", err)
	}
}
