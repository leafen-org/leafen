package servedfiles

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

// A file on its way holds a connection and the file open for as long as whoever
// asked for it takes, and one who asks with no sign-in may be anyone: one of
// them could have the server hold as many as it can hold of anything, by
// reading none of what they asked for. So their files on the way are counted,
// each caller's and all of theirs, and one more past that has the one whose
// reader took nothing for the longest let go: what is read goes on, however
// many read it at once, and what no one reads ends where there is no more room.
// A player whose file was let go of while it was paused asks for the rest of
// it as it goes on.

const (
	// readersFrom is how many files are on their way to one caller at once: a
	// shop's screens or an office's people behind one address are one.
	readersFrom = 1200
	// readersMost is how many are on their way to all who have no sign-in, of
	// the open files a system lets a program have.
	readersMost = 4000
	// readerGone is how long a reader took nothing for when what is on its way
	// to them is let go of for another's.
	readerGone = 20 * time.Second
)

// countedAs is whom a request with no sign-in counts as: each count it is in,
// by its name, with how many times one caller's number that count has.
type countedAs func() map[string]int

type countedKey struct{}

// Counted has the files a request is answered with counted among those on
// their way to whoever has no sign-in, by the counts it is in: the server says
// it of each such request, and of no one's who signed in.
func Counted(ctx context.Context, as func() map[string]int) context.Context {
	return context.WithValue(ctx, countedKey{}, countedAs(as))
}

// readers are the files on their way to whoever has no sign-in.
var readers = &reading{held: map[*reader]bool{}, by: map[string]int{}, drawings: map[[sha256.Size]byte]*drawing{}}

type reading struct {
	mu   sync.Mutex
	held map[*reader]bool
	by   map[string]int
	// drawings are the cleaned drawings held now, by what they were cleaned
	// of, and room what they take together (drawings.go).
	drawings map[[sha256.Size]byte]*drawing
	room     int
}

// reader is one file on its way.
type reader struct {
	of      *reading
	counts  map[string]int
	control *http.ResponseController
	// Kept by of.mu: since when it waits for its reader to take what was
	// written, the zero time while it doesn't; and that it was let go of.
	// And the cleaned drawing it holds, if it is one.
	waits   time.Time
	cut     bool
	drawing *drawing
}

// Hold counts a file on its way to whoever asked for it, until done is called,
// and gives what it is to be written by. Where they, or all with no sign-in,
// have as many as they may and every one is being read, it answers so itself,
// and held is false.
func Hold(ctx context.Context, response http.ResponseWriter) (by http.ResponseWriter, done func(), held bool) {
	as, counted := ctx.Value(countedKey{}).(countedAs)
	if !counted {
		return response, func() {}, true
	}
	one := &reader{of: readers, counts: as(), control: http.NewResponseController(response)}
	if !readers.take(one) {
		RefuseBusy(response)
		return response, func() {}, false
	}
	return &readerResponse{ResponseWriter: response, reader: one}, func() { readers.leave(one) }, true
}

// RefuseBusy answers that there is no room for one more file on its way now.
func RefuseBusy(response http.ResponseWriter) {
	header := response.Header()
	for _, name := range []string{"Content-Disposition", "Content-Length", "ETag", "Last-Modified"} {
		header.Del(name)
	}
	write(header, "text/plain; charset=utf-8", savedPolicy, "")
	header.Set("Cache-Control", notKept)
	header.Set("Retry-After", "30")
	response.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(response, "Too many files are on their way. Try again in a moment.\n")
}

func (all *reading) take(one *reader) bool {
	all.mu.Lock()
	defer all.mu.Unlock()
	for name, times := range one.counts {
		if all.by[name] >= readersFrom*max(times, 1) && !all.letGo(func(each *reader) bool { _, its := each.counts[name]; return its }) {
			return false
		}
	}
	if len(all.held) >= readersMost && !all.letGo(func(*reader) bool { return true }) {
		return false
	}
	all.held[one] = true
	for name := range one.counts {
		all.by[name]++
	}
	return true
}

func (all *reading) leave(one *reader) {
	all.mu.Lock()
	defer all.mu.Unlock()
	all.drop(one)
}

// drop counts one no more; all.mu is held.
func (all *reading) drop(one *reader) {
	if !all.held[one] {
		return
	}
	delete(all.held, one)
	for name := range one.counts {
		if all.by[name]--; all.by[name] <= 0 {
			delete(all.by, name)
		}
	}
	if one.drawing != nil {
		all.undraw(one.drawing)
		one.drawing = nil
	}
}

// letGo ends the one of these whose reader took nothing for the longest, false
// where each took something just now; all.mu is held.
func (all *reading) letGo(of func(*reader) bool) bool {
	var longest *reader
	for each := range all.held {
		if !each.waits.IsZero() && (longest == nil || each.waits.Before(longest.waits)) && of(each) {
			longest = each
		}
	}
	if longest == nil || time.Since(longest.waits) < readerGone {
		return false
	}
	longest.cut = true
	all.drop(longest)
	go longest.end()
	return true
}

// end has the write that waits for a reader fail, which ends the answer and
// closes its connection. Said again for as long as it still waits: a limit put
// off as it was said (a service's own, counted from the last byte) would have
// it wait on.
func (one *reader) end() {
	for range 10 {
		_ = one.control.SetWriteDeadline(time.Unix(1, 0))
		time.Sleep(time.Second)
		one.of.mu.Lock()
		waits := !one.waits.IsZero()
		one.of.mu.Unlock()
		if !waits {
			return
		}
	}
}

// errLetGo is a file let go of as its reader took none of it.
var errLetGo = errors.New("servedfiles: the file's reader took nothing for a while, and another came")

// writing says that what is written waits for its reader from now, or no more.
func (one *reader) writing(since time.Time) error {
	one.of.mu.Lock()
	defer one.of.mu.Unlock()
	one.waits = since
	if one.cut {
		return errLetGo
	}
	return nil
}

type readerResponse struct {
	http.ResponseWriter
	reader *reader
}

func (response *readerResponse) Unwrap() http.ResponseWriter { return response.ResponseWriter }

func (response *readerResponse) Write(part []byte) (int, error) {
	if err := response.reader.writing(time.Now()); err != nil {
		_ = response.reader.writing(time.Time{})
		return 0, err
	}
	n, err := response.ResponseWriter.Write(part)
	return n, errors.Join(err, response.reader.writing(time.Time{}))
}
