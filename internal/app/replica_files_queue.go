package app

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The files that wait to go to the replica, in the order they go. A replica
// that starts lacks every file there is, half a million of them on a large
// server, so a look holds the first so many of them and counts the rest: they
// are found again once those have gone.

// replicaFilesHeldMost is how many files that wait are held at once, of the
// quick and of the long each: about what goes until the folder is due to be
// looked through again.
const replicaFilesHeldMost = 32 << 10

// replicaFilesBeyond is what waits past those held.
type replicaFilesBeyond struct {
	quick, long int
	// left is those of them a server taking over now would go on without.
	left replicaFilesLeft
	// since is since when the one waiting longest waits.
	since time.Time
}

func (beyond replicaFilesBeyond) files() int { return beyond.quick + beyond.long }

// replicaFilesFound is what a look finds the replica lacks.
type replicaFilesFound struct {
	sending *replicaFilesSending
	began   time.Time
	// builtin says whether a file is a built-in app's.
	builtin     func(replicaFile) bool
	quick, long replicaFilesFirst
	beyond      replicaFilesBeyond
}

func (sending *replicaFilesSending) finds(began time.Time, builtin func(replicaFile) bool) *replicaFilesFound {
	return &replicaFilesFound{sending: sending, began: began, builtin: builtin}
}

func (found *replicaFilesFound) add(file replicaFile) {
	ranked := found.sending.ranked(file)
	if ranked.rank <= replicaRankPerson {
		found.quick.add(ranked, found.past(&found.beyond.quick))
	} else {
		found.long.add(ranked, found.past(&found.beyond.long))
	}
}

// past counts a file that isn't held.
func (found *replicaFilesFound) past(count *int) func(replicaFile) {
	return func(file replicaFile) {
		*count++
		wait, _ := found.wait(file)
		if wait.left {
			found.beyond.left.add(file.path, file.bytes)
		}
		if found.beyond.since.IsZero() || wait.since.Before(found.beyond.since) {
			found.beyond.since = wait.since
		}
	}
}

// files are those held, in the order they go.
func (found *replicaFilesFound) files() (quick, long []replicaFile) {
	return found.quick.files(found.past(&found.beyond.quick)), found.long.files(found.past(&found.beyond.long))
}

// wait is since when a file waits — found before, since then; else since it
// was put in, which the look before would have found, had it been earlier —
// and whether this look is the first to find it. With more waiting than was
// held, one not held may have waited as long as any of those did.
func (found *replicaFilesFound) wait(file replicaFile) (wait replicaFileWait, first bool) {
	sending := found.sending
	before, waited := sending.waits[file.path]
	since := before.since
	switch {
	case waited:
	case sending.beyond.files() > 0:
		since = sending.beyond.since
	default:
		first, since = true, file.modified
		if since.Before(sending.lookedAt) {
			since = sending.lookedAt
		}
		if since.After(found.began) {
			since = found.began
		}
	}
	return replicaFileWait{since: since, bytes: file.bytes, left: replicaLeftPathTaken(file.path) && !found.builtin(file)}, first
}

// replicaFilesFirst are the first replicaFilesHeldMost of the files given it,
// in the order they go.
type replicaFilesFirst struct {
	held []replicaFileRanked
	// last is the last that may be held, once more were given.
	last *replicaFileRanked
}

// add gives it a file; past is told of each it doesn't hold.
func (first *replicaFilesFirst) add(file replicaFileRanked, past func(replicaFile)) {
	if first.last != nil && first.last.compare(file) <= 0 {
		past(file.replicaFile)
		return
	}
	if first.held = append(first.held, file); len(first.held) == 2*replicaFilesHeldMost {
		first.cut(past)
	}
}

func (first *replicaFilesFirst) cut(past func(replicaFile)) {
	slices.SortFunc(first.held, replicaFileRanked.compare)
	if len(first.held) <= replicaFilesHeldMost {
		return
	}
	for _, file := range first.held[replicaFilesHeldMost:] {
		past(file.replicaFile)
	}
	clear(first.held[replicaFilesHeldMost:])
	first.held = first.held[:replicaFilesHeldMost]
	last := first.held[replicaFilesHeldMost-1]
	first.last = &last
}

// files are those it holds, in the order they go.
func (first *replicaFilesFirst) files(past func(replicaFile)) []replicaFile {
	first.cut(past)
	files := make([]replicaFile, len(first.held))
	for at, file := range first.held {
		files[at] = file.replicaFile
	}
	return files
}

// replicaFileRanked is a file with what its turn goes by: the server's own few
// files first — its secrets and keys, without which nothing restored opens —,
// then what people put in, the newest first, as that is nowhere else yet, then
// their larger files, the smaller first, then the apps' files, which can be
// installed again, and last what an upload has brought so far, gone once its
// file is whole. One that failed goes after the others, so it never holds them
// up.
type replicaFileRanked struct {
	replicaFile
	rank   int
	failed bool
}

func (sending *replicaFilesSending) ranked(file replicaFile) replicaFileRanked {
	return replicaFileRanked{replicaFile: file, rank: replicaFileRank(file), failed: sending.failed[file.path]}
}

func (file replicaFileRanked) compare(other replicaFileRanked) int {
	order := cmp.Or(compareFalseFirst(file.failed, other.failed), cmp.Compare(file.rank, other.rank))
	if order == 0 && file.rank == replicaRankPerson {
		order = other.modified.Compare(file.modified)
	}
	return cmp.Or(order, cmp.Compare(file.bytes, other.bytes), strings.Compare(file.path, other.path))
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
