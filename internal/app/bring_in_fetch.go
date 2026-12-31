package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/keptroom"
	"leafen.org/leafen/internal/outbound"
)

// A file on its way from another server. What came stays on the disk with the
// tag that names it: broken off, or this server started again, it is gone on
// with from there, and from its first byte where it was made anew meanwhile.

var (
	// errBringInFileLarger is a file longer than its server said it is.
	errBringInFileLarger = errors.New("the file is longer than it was said to be")
	// errBringInFileDamaged is one that isn't what its tag says, or shorter than was said.
	errBringInFileDamaged = errors.New("the file isn't as its server keeps it")
	// errBringInNoRoom is a disk that is full.
	errBringInNoRoom = errors.New("this server's disk has no room for the file")
)

const (
	// bringInHead is how much of a file tells what it is.
	bringInHead = 64
	// bringInComingSuffix names a file on its way, and bringInTagSuffix what its tag is kept in, beside it.
	bringInComingSuffix = ".coming"
	bringInTagSuffix    = ".tag"
)

// bringInFetchRests are how long a file broken off is left before each time it is gone on with: three times in a minute.
var bringInFetchRests = []time.Duration{2 * time.Second, 15 * time.Second, 40 * time.Second}

var (
	// bringInPaceEvery is how often how fast a file comes is looked at. One that
	// brought less than bringInPaceQuick since the last look gives up its place among
	// those that come at once and goes on beside them, for as long as it needs: a large
	// file on a slow line does come. One that brought less than bringInPaceLeast in
	// bringInPaceLooks of them is given up, as broken off, to be gone on with from where
	// it is; so is one still coming after bringInFetchLongest.
	bringInPaceEvery    = time.Minute
	bringInPaceQuick    = int64(15 << 20)
	bringInPaceLeast    = int64(600 << 10)
	bringInFetchLongest = 72 * time.Hour
)

const bringInPaceLooks = 5

// errBringInSlow is a file that comes too slowly to ever be there.
var errBringInSlow = errors.New("the file comes too slowly")

// bringInPace looks at how fast a file comes until ctx is over, and ends it with
// errBringInSlow. waits says that nothing is to come meanwhile: the other server
// asked to be left alone, or what is here is counted over, which takes a slow disk
// longer than a file has to come.
func bringInPace(ctx context.Context, task *bringInTask, waits *atomic.Bool, end context.CancelCauseFunc) {
	looks, began := time.NewTicker(bringInPaceEvery), time.Now()
	defer looks.Stop()
	came := []int64{task.came.Load()}
	for {
		select {
		case <-ctx.Done():
			return
		case <-looks.C:
		}
		now := task.came.Load()
		if now-came[len(came)-1] < bringInPaceQuick && task.aside != nil {
			task.aside()
		}
		if waits.Load() {
			came = []int64{now}
			continue
		}
		if came = append(came, now); len(came) > bringInPaceLooks {
			came = came[len(came)-1-bringInPaceLooks:]
			if now-came[0] < bringInPaceLeast {
				end(errBringInSlow)
				return
			}
		}
		if time.Since(began) > bringInFetchLongest {
			end(errBringInSlow)
			return
		}
	}
}

// bringInFetchBusyMost is how long a server that is asked too much is waited for in all.
const bringInFetchBusyMost = 10 * time.Minute

// bringInFetchAsk is a file to be fetched: from where, to where, how long it is
// at most by what was said of it (0 where nothing was), and whether this server
// has the room.
type bringInFetchAsk struct {
	From func(ctx context.Context, from int64, tag string) (*outbound.Taken, error)
	Path string
	Most int64
	Room func(bytes int64) error
	// Begins, where given, says whether the first bringInHead bytes are of such a file.
	Begins func(head []byte) error
}

// fetchBringInFile brings a file, going on where it broke off, and answers what
// it hashes to. One that comes too slowly broke off (bringInPace).
func fetchBringInFile(ctx context.Context, task *bringInTask, ask bringInFetchAsk) (string, error) {
	coming, end := context.WithCancelCause(ctx)
	defer end(nil)
	waits := &atomic.Bool{}
	waits.Store(true)
	go bringInPace(coming, task, waits, end)
	sha256, err := fetchBringInWhole(coming, task, ask, waits)
	if err != nil && ctx.Err() == nil && errors.Is(context.Cause(coming), errBringInSlow) {
		return "", fmt.Errorf("%w: %w", outbound.ErrBrokeOff, errBringInSlow)
	}
	return sha256, err
}

func fetchBringInWhole(ctx context.Context, task *bringInTask, ask bringInFetchAsk, waits *atomic.Bool) (string, error) {
	if err := os.MkdirAll(filepath.Dir(ask.Path), 0o700); err != nil {
		return "", bringInWriteFailure(err)
	}
	file, err := os.OpenFile(ask.Path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return "", bringInWriteFailure(err)
	}
	defer file.Close()
	// All of it may have come before this server stopped: asked for from past its end, there would be no answer.
	if from, tag, err := bringInKeptOf(file, ask.Path); err != nil {
		return "", bringInWriteFailure(err)
	} else if from > 0 && bringInDigestTag.MatchString(tag) {
		task.got.Store(from)
		task.size.Store(from)
		if sha256, err := digestBringInFile(file); err != nil || `"`+sha256+`"` == tag {
			return sha256, err
		}
	}
	broke, busy, furthest := 0, time.Duration(0), task.got.Load()
	for {
		waits.Store(false)
		sha256, err := fetchBringInOnce(ctx, task, file, ask, waits)
		if err == nil || ctx.Err() != nil {
			return sha256, errors.Join(err, ctx.Err())
		}
		// What came further than it ever was has its tries again: one made anew each time doesn't.
		if got := task.got.Load(); got > furthest && errors.Is(err, outbound.ErrBrokeOff) {
			broke, furthest = 0, got
		}
		rest, said := time.Duration(0), (*outbound.LeafenSaid)(nil)
		switch {
		case errors.As(err, &said) && said.After > 0 && busy < bringInFetchBusyMost:
			rest = said.After
			busy += rest
			waits.Store(true)
		case (errors.Is(err, outbound.ErrBrokeOff) || errors.Is(err, outbound.ErrNoLeafen) || errors.Is(err, outbound.ErrNoFile)) && broke < len(bringInFetchRests):
			rest = bringInFetchRests[broke]
			broke++
		default:
			return "", err
		}
		select {
		case <-time.After(rest):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// fetchBringInOnce asks for what is still missing and writes it as it comes.
func fetchBringInOnce(ctx context.Context, task *bringInTask, file *os.File, ask bringInFetchAsk, waits *atomic.Bool) (string, error) {
	from, tag, err := bringInKeptOf(file, ask.Path)
	if err != nil {
		return "", bringInWriteFailure(err)
	}
	taken, err := ask.From(ctx, from, tag)
	if err != nil {
		return "", err
	}
	defer taken.Body.Close()
	if from = taken.From; from == 0 {
		if err := file.Truncate(0); err != nil {
			return "", bringInWriteFailure(err)
		}
	}
	if taken.Tag != tag {
		if err := os.WriteFile(ask.Path+bringInTagSuffix, []byte(taken.Tag), 0o600); err != nil {
			return "", bringInWriteFailure(err)
		}
	}
	size, most, longer := taken.Size, int64(bringin.FileMost), bringin.ErrTooLarge(bringin.FileMost)
	if ask.Most > 0 && ask.Most < most {
		most, longer = ask.Most, errBringInFileLarger
	}
	if size > most {
		return "", longer
	}
	task.size.Store(size)
	task.got.Store(from)
	if ask.Room != nil {
		if err := ask.Room(bringInRoomFor(size, from)); err != nil {
			return "", err
		}
	}
	if _, err := file.Seek(from, io.SeekStart); err != nil {
		return "", bringInWriteFailure(err)
	}
	// One byte past what it may be tells a longer one.
	came, err := io.Copy(&bringInWriting{file: file, task: task, ask: ask}, io.LimitReader(taken.Body, most-from+1))
	at := from + came
	switch {
	case err != nil:
		return "", err
	case at > most:
		return "", longer
	case size >= 0 && at < size:
		return "", outbound.ErrBrokeOff
	}
	waits.Store(true)
	return wholeBringInFile(file, at, taken.Tag)
}

// wholeBringInFile is what a file that is all there hashes to, held to the tag
// that names it where the tag is its digest, as a Leafen's is.
func wholeBringInFile(file *os.File, size int64, tag string) (string, error) {
	if err := file.Truncate(size); err != nil {
		return "", bringInWriteFailure(err)
	}
	if err := file.Sync(); err != nil {
		return "", bringInWriteFailure(err)
	}
	sum, err := digestBringInFile(file)
	if err != nil {
		return "", err
	}
	if bringInDigestTag.MatchString(tag) && `"`+sum+`"` != tag {
		// What is here is no one's: the next try begins it anew.
		return "", errors.Join(errBringInFileDamaged, file.Truncate(0))
	}
	return sum, nil
}

func digestBringInFile(file *os.File) (string, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// bringInDigestTag is a tag that is the file's own digest, as a Leafen's is.
var bringInDigestTag = regexp.MustCompile(`^"[0-9a-f]{64}"$`)

// bringInKeptOf is how much of a file came before, and the tag it came by.
func bringInKeptOf(file *os.File, path string) (int64, string, error) {
	held, err := file.Stat()
	if err != nil {
		return 0, "", err
	}
	tag, err := os.ReadFile(path + bringInTagSuffix)
	switch {
	case errors.Is(err, os.ErrNotExist) || err == nil && len(tag) == 0:
		return 0, "", nil
	case err != nil:
		return 0, "", err
	}
	return held.Size(), string(tag), nil
}

// bringInRoomFor is the room a file needs from where it is: for the rest of it,
// and once more for what is made of it.
func bringInRoomFor(size, got int64) int64 {
	if size < 0 {
		return 0
	}
	return size - min(got, size) + size
}

// bringInRoomEvery is after how much of a file the disk is looked at again, as
// others write to it meanwhile.
const bringInRoomEvery = 32 << 20

// bringInWriting writes what comes, says how far it is, and stops while the disk still has room.
type bringInWriting struct {
	file  *os.File
	task  *bringInTask
	ask   bringInFetchAsk
	since int64
	head  []byte
}

func (writing *bringInWriting) Write(came []byte) (int, error) {
	// What isn't of the kind is known by its first bytes, and the rest of it isn't waited for.
	if writing.ask.Begins != nil && writing.task.got.Load() < bringInHead {
		if writing.head == nil && writing.task.got.Load() > 0 {
			writing.head = make([]byte, writing.task.got.Load())
			if _, err := writing.file.ReadAt(writing.head, 0); err != nil {
				return 0, err
			}
		}
		if writing.head = append(writing.head, came...); len(writing.head) >= bringInHead {
			if err := writing.ask.Begins(writing.head[:bringInHead]); err != nil {
				return 0, err
			}
		}
	}
	written, err := writing.file.Write(came)
	writing.task.got.Add(int64(written))
	writing.task.came.Add(int64(written))
	if err != nil {
		return written, bringInWriteFailure(err)
	}
	if writing.since += int64(written); writing.since >= bringInRoomEvery && writing.ask.Room != nil {
		writing.since = 0
		if err := writing.ask.Room(bringInRoomFor(writing.task.size.Load(), writing.task.got.Load())); err != nil {
			return written, err
		}
	}
	return written, nil
}

func bringInWriteFailure(err error) error {
	if keptroom.Full(err) {
		return errors.Join(errBringInNoRoom, err)
	}
	return err
}
