package pdfpages

import (
	"bufio"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"time"
)

// The engine's side: requests in, answers out, until its input closes.

const (
	// memoryMost is the most memory the engine's process may take; past it,
	// it ends. Compiled the first time it takes about 400 MB, and 50 to 100
	// after, for a page of text.
	memoryMost = 1 << 30
	// memoryKept is what it may go on with after a request: past it the
	// engine is made anew, as a sandbox's memory never shrinks.
	memoryKept = 200 << 20
)

func init() {
	if os.Getenv(workerVariable) == workerVersion {
		os.Exit(serveApart())
	}
}

func serveApart() int {
	runtime.GOMAXPROCS(2)
	debug.SetGCPercent(50)
	// Where the system ends processes when memory runs out, this one goes
	// first (Linux; elsewhere the file isn't there).
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
	go func() {
		for range time.Tick(20 * time.Millisecond) {
			if memoryTaken() > memoryMost {
				os.Exit(3)
			}
		}
	}()
	// The engine's own prints stay out of the answers.
	answers := os.Stdout
	os.Stdout = os.Stderr
	serve(context.Background(), os.Stdin, answers, os.Getenv(cacheVariable))
	return 0
}

// memoryTaken is how much memory this process holds.
func memoryTaken() uint64 {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(samples)
	if samples[0].Value.Kind() != metrics.KindUint64 || samples[1].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return samples[0].Value.Uint64() - samples[1].Value.Uint64()
}

func serve(ctx context.Context, input io.Reader, output io.Writer, cache string) {
	out := bufio.NewWriterSize(output, 64<<10)
	to, from := gob.NewEncoder(out), gob.NewDecoder(bufio.NewReaderSize(input, 64<<10))
	say := func(got answer) bool { return to.Encode(&got) == nil && out.Flush() == nil }
	pdfium, err := newEngine(ctx, cache)
	if err != nil {
		say(answer{Refused: refusedUnavailable, Why: err.Error()})
		return
	}
	defer pdfium.close()
	if !say(answer{}) {
		return
	}
	if memoryTaken() > memoryKept && runsApart() {
		// What compiling it took goes back at once: it may wait a minute for its first request.
		debug.FreeOSMemory()
	}
	for {
		var wanted request
		if err := from.Decode(&wanted); err != nil {
			return
		}
		got := pdfium.handle(wanted)
		if !say(got) {
			return
		}
		wanted, got = request{}, answer{}
		if memoryTaken() > memoryKept && runsApart() {
			if err := pdfium.renew(); err != nil {
				return
			}
			debug.FreeOSMemory()
		}
	}
}

// handle does one request. What the engine trips over refuses the file, and
// the engine, whose state can't be told after it, is made anew.
func (pdfium *engine) handle(wanted request) (got answer) {
	defer func() {
		if recovered := recover(); recovered != nil {
			got = answer{Refused: refusedUnavailable, Why: fmt.Sprint(recovered)}
			pdfium.broken = true
		}
		if pdfium.broken {
			if err := pdfium.renew(); err != nil {
				got = answer{Refused: refusedUnavailable, Why: err.Error()}
			}
		}
	}()
	held, need, err := pdfium.file(wanted)
	if need {
		return answer{Need: true}
	}
	if err == nil {
		switch wanted.Op {
		case opPages:
			got.Sizes, err = pdfium.sizes(held)
		case opDraw:
			got.Bytes, err = pdfium.draw(held, wanted.Page, wanted.Width)
		case opWrite:
			got.Bytes, err = pdfium.write(held, wanted.Drawings, wanted.Added)
		default:
			err = errors.New("no such request")
		}
		if held.key == "" {
			pdfium.shut(held)
		}
	}
	if err == nil {
		return got
	}
	// The reason is said beside its words, once (answer.err).
	got = answer{Why: strings.TrimPrefix(strings.TrimPrefix(err.Error(), ErrUnreadable.Error()+": "), ErrProtected.Error()+": ")}
	switch {
	case errors.Is(err, ErrProtected):
		got.Refused = refusedProtected
	case errors.Is(err, ErrUnreadable):
		got.Refused = refusedUnreadable
	default:
		got.Refused = refusedUnavailable
	}
	return got
}
