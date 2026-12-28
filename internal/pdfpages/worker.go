package pdfpages

import (
	"bufio"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/childstart"
	"leafen.org/leafen/internal/commandline"
)

// The server's side of the engine: this same program, started again with
// workerVariable set (serve.go), which takes requests on its input and
// answers on its output, one at a time, and keeps the last files it opened.
// At most workersMost run at once, the first when a PDF is first asked for, or
// is soon to be (Ready); one that has had nothing to do for idleMost ends, and
// its memory — a page drawn takes 50 to 100 MB, and an engine never gives back
// what it took — goes back to the computer with it. One that runs past its time or its
// memory is ended, and only what it was asked fails. Where no process can be
// started (a phone), the engine runs in the server, in its sandbox alone.

const (
	workerVariable = "LEAFEN_PDF_WORKER"
	workerVersion  = "1"
	cacheVariable  = "LEAFEN_PDF_CACHE"

	workersMost = 2
	idleMost    = time.Minute
	// startMost is how long an engine may take to be ready: the first time
	// on a computer it is compiled (two to three seconds of work here, many
	// times that on a small busy one), then read from the cache.
	startMost = 5 * time.Minute
	// requestMost is how long one request may take once the engine is ready.
	requestMost = 45 * time.Second
	// brokeFor is how long a file that ended its engine isn't tried again.
	brokeFor = 5 * time.Minute
)

const (
	opPages = iota + 1
	opDraw
	opWrite
)

// request is what the engine is asked; PDF is left out the first time of a
// file with a Key, which the engine may hold.
type request struct {
	Op       int
	Key      string
	PDF      []byte
	Page     int
	Width    int
	Drawings []Drawing
	Added    []Page
}

// answer is what it answers: Need where it doesn't hold the file, Refused
// the reason it can't.
type answer struct {
	Need    bool
	Sizes   []Size
	Bytes   []byte
	Refused refusal
	Why     string
}

type refusal int

const (
	refusedNot refusal = iota
	refusedProtected
	refusedUnreadable
	refusedUnavailable
)

func (a answer) err() error {
	switch a.Refused {
	case refusedNot:
		return nil
	case refusedProtected:
		return fmt.Errorf("%w: %s", ErrProtected, a.Why)
	case refusedUnreadable:
		return fmt.Errorf("%w: %s", ErrUnreadable, a.Why)
	}
	return fmt.Errorf("%w: %s", ErrUnavailable, a.Why)
}

// worker is one engine and its pipes.
type worker struct {
	to   *gob.Encoder
	out  *bufio.Writer
	from *gob.Decoder
	stop func()
	// keys are the files it likely holds, the last opened last.
	keys []string
	idle *time.Timer
}

var engines = struct {
	mu    sync.Mutex
	turns chan struct{}
	free  []*worker
	cache string
	// broke are the files that ended an engine, until when they aren't tried.
	broke map[string]time.Time
	// first is held while the first engine starts, which may compile it, and
	// compiled says it did: another asked for meanwhile reads what it made.
	first    sync.Mutex
	compiled atomic.Bool
}{turns: make(chan struct{}, workersMost), broke: map[string]time.Time{}}

// UseCache has the engine's compiled code kept in a folder of the server's
// own, which only it may write: it is run as it is read. Without one each
// engine started compiles it again.
func UseCache(folder string) {
	engines.mu.Lock()
	defer engines.mu.Unlock()
	engines.cache = folder
}

// Ready starts an engine, where none runs, for a PDF that is likely asked of it
// within the minute one waits: where it wasn't compiled yet, that is by far the
// longest part of the first request. It doesn't wait for the engine, and one
// that doesn't start is told of by the request that needs it.
func Ready() {
	engines.mu.Lock()
	runs := len(engines.free) > 0 || len(engines.turns) > 0
	engines.mu.Unlock()
	if runs {
		return
	}
	select {
	case engines.turns <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-engines.turns }()
		defer func() { _ = recover() }()
		engines.first.Lock()
		defer engines.first.Unlock()
		// Given before the others go on: one that waited for it has it.
		if one, err := startNext(); err == nil {
			give(one)
		}
	}()
}

// ask has an engine do a request, in its turn. One whose asker left goes on
// to its end, so that the engine is there for the next.
func ask(ctx context.Context, wanted request, read func(context.Context) ([]byte, error)) (answer, error) {
	engines.mu.Lock()
	until, broke := engines.broke[wanted.Key]
	if broke && time.Now().After(until) {
		delete(engines.broke, wanted.Key)
		broke = false
	}
	engines.mu.Unlock()
	if broke && wanted.Key != "" {
		return answer{}, fmt.Errorf("%w: the file ended the engine a moment ago", ErrUnavailable)
	}
	select {
	case engines.turns <- struct{}{}:
	case <-ctx.Done():
		return answer{}, ctx.Err()
	}
	type outcome struct {
		answer
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() { <-engines.turns }()
		// A defect in the turn is its error, never the server's end.
		defer func() {
			if recovered := recover(); recovered != nil {
				done <- outcome{err: fmt.Errorf("%w: the engine's turn stopped: %v", ErrUnavailable, recovered)}
			}
		}()
		got, err := serveOne(ctx, wanted, read)
		done <- outcome{got, err}
	}()
	select {
	case got := <-done:
		return got.answer, got.err
	case <-ctx.Done():
		return answer{}, ctx.Err()
	}
}

func serveOne(ctx context.Context, wanted request, read func(context.Context) ([]byte, error)) (answer, error) {
	one, err := take(wanted.Key)
	if err != nil {
		return answer{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if wanted.Key == "" || !slices.Contains(one.keys, wanted.Key) {
		if wanted.PDF, err = readWhole(ctx, read); err != nil {
			give(one)
			return answer{}, err
		}
	}
	got, err := one.ask(wanted, requestMost)
	if err == nil && got.Need {
		if wanted.PDF, err = readWhole(ctx, read); err != nil {
			give(one)
			return answer{}, err
		}
		got, err = one.ask(wanted, requestMost)
	}
	if err != nil {
		one.stop()
		if wanted.Key != "" {
			engines.mu.Lock()
			if len(engines.broke) > 1000 {
				engines.broke = map[string]time.Time{}
			}
			engines.broke[wanted.Key] = time.Now().Add(brokeFor)
			engines.mu.Unlock()
		}
		return answer{}, fmt.Errorf("%w: the engine ended: %v", ErrUnavailable, err)
	}
	one.holds(wanted.Key)
	give(one)
	return got, got.err()
}

func readWhole(ctx context.Context, read func(context.Context) ([]byte, error)) ([]byte, error) {
	pdf, err := read(ctx)
	if err != nil {
		return nil, err
	}
	if len(pdf) == 0 || len(pdf) > BytesMost {
		return nil, fmt.Errorf("%w: it has %d bytes", ErrUnreadable, len(pdf))
	}
	return pdf, nil
}

func (one *worker) holds(key string) {
	if key == "" {
		return
	}
	one.keys = append(slices.DeleteFunc(one.keys, func(held string) bool { return held == key }), key)
	if len(one.keys) > filesHeld {
		one.keys = one.keys[1:]
	}
}

// ask sends a request and reads its answer; past most the engine is ended,
// which ends the reading.
func (one *worker) ask(wanted request, most time.Duration) (answer, error) {
	limit := time.AfterFunc(most, one.stop)
	defer limit.Stop()
	var got answer
	if err := one.to.Encode(&wanted); err != nil {
		return got, err
	}
	if err := one.out.Flush(); err != nil {
		return got, err
	}
	err := one.from.Decode(&got)
	return got, err
}

// take gives a free engine, one that holds the file if there is one, or
// starts another. While the first of all starts, the others wait for what it
// compiles, instead of each compiling the same beside it.
func take(key string) (*worker, error) {
	if one := waiting(key); one != nil {
		return one, nil
	}
	engines.first.Lock()
	if engines.compiled.Load() {
		engines.first.Unlock()
		if one := waiting(key); one != nil {
			return one, nil
		}
		return startNext()
	}
	defer engines.first.Unlock()
	return startNext()
}

// waiting is a free engine, taken, or nil.
func waiting(key string) *worker {
	engines.mu.Lock()
	defer engines.mu.Unlock()
	count := len(engines.free)
	if count == 0 {
		return nil
	}
	at := slices.IndexFunc(engines.free, func(one *worker) bool { return key != "" && slices.Contains(one.keys, key) })
	if at < 0 {
		at = count - 1
	}
	one := engines.free[at]
	engines.free = slices.Delete(engines.free, at, at+1)
	one.idle.Stop()
	return one
}

// startNext starts an engine; once one has, what it runs is compiled.
func startNext() (*worker, error) {
	engines.mu.Lock()
	cache := engines.cache
	engines.mu.Unlock()
	one, err := start(cache)
	if err == nil {
		engines.compiled.Store(true)
	}
	return one, err
}

// give has an engine wait for the next request, for idleMost.
func give(one *worker) {
	engines.mu.Lock()
	defer engines.mu.Unlock()
	engines.free = append(engines.free, one)
	one.idle = time.AfterFunc(idleMost, func() {
		engines.mu.Lock()
		at := slices.Index(engines.free, one)
		if at >= 0 {
			engines.free = slices.Delete(engines.free, at, at+1)
		}
		engines.mu.Unlock()
		if at >= 0 {
			one.stop()
		}
	})
}

// runsApart says whether the platform starts processes.
func runsApart() bool { return runtime.GOOS != "ios" && runtime.GOOS != "android" }

func start(cache string) (*worker, error) {
	if cache != "" {
		// Used now: a start of the server clears what has lain a day.
		if err := os.MkdirAll(cache, 0o700); err == nil {
			_ = os.Chtimes(cache, time.Now(), time.Now())
		} else {
			cache = ""
		}
	}
	var one *worker
	var err error
	if runsApart() {
		one, err = startApart(cache)
	} else {
		one = startHere(cache)
	}
	if err != nil {
		return nil, err
	}
	// Its first answer says it is ready.
	limit := time.AfterFunc(startMost, one.stop)
	defer limit.Stop()
	var ready answer
	if err := one.from.Decode(&ready); err != nil {
		one.stop()
		return nil, fmt.Errorf("the engine didn't start: %w", err)
	}
	if ready.Refused != refusedNot {
		one.stop()
		return nil, errors.New(ready.Why)
	}
	return one, nil
}

func startApart(cache string) (*worker, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	command := exec.Command(executable)
	command.Env = []string{workerVariable + "=" + workerVersion, cacheVariable + "=" + cache}
	command.Stderr = io.Discard
	commandline.NoConsoleWindow(command)
	input, output, err := childstart.Start(command)
	if err != nil {
		return nil, err
	}
	out := bufio.NewWriterSize(input, 64<<10)
	return &worker{to: gob.NewEncoder(out), out: out, from: gob.NewDecoder(bufio.NewReaderSize(output, 64<<10)), stop: sync.OnceFunc(func() {
		_ = command.Process.Kill()
		_ = input.Close()
		_ = output.Close()
		go func() { _ = command.Wait() }()
	})}, nil
}

// startHere runs the engine in the server, on pipes as if it were apart.
func startHere(cache string) *worker {
	ctx, cancel := context.WithCancel(context.Background())
	fromServer, toEngine := io.Pipe()
	fromEngine, toServer := io.Pipe()
	go func() {
		// A defect in the engine here ends it as an engine apart ends: its
		// answers stop, and the server reads that as the engine broken.
		defer func() {
			if recovered := recover(); recovered != nil {
				_ = toServer.CloseWithError(fmt.Errorf("%w: the engine stopped: %v", ErrUnavailable, recovered))
			}
		}()
		serve(ctx, fromServer, toServer, cache)
		_ = toServer.Close()
	}()
	out := bufio.NewWriterSize(toEngine, 64<<10)
	return &worker{to: gob.NewEncoder(out), out: out, from: gob.NewDecoder(fromEngine), stop: sync.OnceFunc(func() {
		cancel()
		_ = toEngine.Close()
		_ = fromServer.Close()
		_ = fromEngine.Close()
	})}
}
