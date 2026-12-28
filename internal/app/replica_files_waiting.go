package app

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// How much waits to reach the replica and about how long it takes, for the
// standby's question before it takes over: the files still on their way then
// are the ones it goes on without until the server it replaces sends them
// (replica_left_behind.go).

// replicaFileWait is a path the replica lacks as it is now: since when, the
// file's bytes, and whether a server taking over now would go on without it
// until this one sends it. A file that went is none of those, nor is what an
// upload under way has brought so far, nor a built-in app's, which a server
// that lacks it puts back itself (app_platform_files_back.go).
type replicaFileWait struct {
	since time.Time
	bytes int64
	left  bool
}

// replicaFilesLeft is files that aren't where they go yet, as the primary's
// beat, the screens and agents say them.
type replicaFilesLeft struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
	// Seconds is about how long they take at the pace of late, 0 unknown.
	Seconds int `json:"seconds,omitzero"`
}

// onlyBuiltinWaits is whether nothing waits but files of built-in apps,
// which a server that lacks them puts back itself (app_platform_files_back.go).
func (sync *replicaFileSync) onlyBuiltinWaits() bool {
	builtin := toldBuiltinAppFiles(sync.app)
	for path := range sync.sending.waits {
		if !builtin(replicaFile{path: path}) {
			return false
		}
	}
	return sync.sending.beyond.files() == 0
}

// add counts a file. What the storage keeps of a file beside it goes with it
// and is no file of a person's.
func (left *replicaFilesLeft) add(path string, bytes int64) {
	if !strings.HasSuffix(path, storedFileAttributesSuffix) {
		left.Files++
	}
	left.Bytes += bytes
}

// less is it without a file that was counted.
func (left replicaFilesLeft) less(file replicaLeftFile) replicaFilesLeft {
	if !strings.HasSuffix(file.Path, storedFileAttributesSuffix) {
		left.Files--
	}
	left.Bytes -= file.Bytes
	return left
}

// and is both together, the one after the other.
func (left replicaFilesLeft) and(more replicaFilesLeft) replicaFilesLeft {
	return replicaFilesLeft{Files: left.Files + more.Files, Bytes: left.Bytes + more.Bytes, Seconds: left.Seconds + more.Seconds}
}

// leftNow is the files that wait and would come to a server taking over only
// afterwards, less what of one on its way has gone already.
func (sending *replicaFilesSending) leftNow() replicaFilesLeft {
	left := sending.beyond.left
	for path, wait := range sending.waits {
		if wait.left {
			left.add(path, wait.bytes)
		}
	}
	going := max(left.Bytes-sending.pace.partway.Load(), 0)
	left.Seconds = sending.pace.secondsFor(going)
	return left
}

// replicaPaceOver is how much of the sending's time its pace is taken from.
const replicaPaceOver = time.Minute

// replicaPace is how fast files went while any was on its way, over the last
// minute of that.
type replicaPace struct {
	// moved is every byte that went; partway, those of files not whole at
	// the place yet.
	moved, partway atomic.Int64

	mu     sync.Mutex
	at     time.Time
	before int64
	steps  []replicaPaceStep
}

type replicaPaceStep struct {
	took  time.Duration
	bytes int64
}

// look takes the pace since the last look, with going telling whether a file
// is on its way: the time between files isn't theirs.
func (pace *replicaPace) look(now time.Time, going bool) {
	pace.mu.Lock()
	defer pace.mu.Unlock()
	moved := pace.moved.Load()
	step := replicaPaceStep{took: now.Sub(pace.at), bytes: moved - pace.before}
	first := pace.at.IsZero()
	pace.at, pace.before = now, moved
	if first || (step.bytes == 0 && !going) {
		return
	}
	pace.steps = append(pace.steps, step)
	var took time.Duration
	for index := len(pace.steps) - 1; index >= 0; index-- {
		if took += pace.steps[index].took; took >= replicaPaceOver {
			pace.steps = pace.steps[index:]
			break
		}
	}
}

// secondsFor is about how long bytes take at that pace, 0 unknown.
func (pace *replicaPace) secondsFor(bytes int64) int {
	pace.mu.Lock()
	defer pace.mu.Unlock()
	var took time.Duration
	var went int64
	for _, step := range pace.steps {
		took, went = took+step.took, went+step.bytes
	}
	if went <= 0 || took <= 0 || bytes <= 0 {
		return 0
	}
	return int(min(math.Ceil(float64(bytes)/float64(went)*took.Seconds()), math.MaxInt32))
}

// part counts one file's way: its bytes as they go, and at the end none of
// it partway any more.
func (pace *replicaPace) part() (count func(int), end func()) {
	var bytes atomic.Int64
	return func(read int) {
			bytes.Add(int64(read))
			pace.moved.Add(int64(read))
			pace.partway.Add(int64(read))
		}, func() {
			pace.partway.Add(-bytes.Swap(0))
		}
}
