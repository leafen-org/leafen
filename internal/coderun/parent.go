package coderun

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"leafen.org/leafen/internal/childstart"
)

// child is a child process as the server holds it. One run is on it at a time.
type child struct {
	owner string
	in    io.WriteCloser
	out   *bufio.Reader
	pid   int
	ends  func()
	ended sync.Once
	// words are the last the process itself said, as it was ended for want of memory.
	words *lastWords
	// loaded are the modules it has, by name.
	loaded map[string]bool
	mu     sync.Mutex
	// running is the run it is on, 0 between two, compiles says the run's
	// module is being compiled, held is the most memory the child was seen to
	// hold in it, and why what ended the child during it.
	running, last int64
	compiles      bool
	held          uint64
	why           error
	gone          bool
}

// uncompiled is a module that doesn't compile, or not within its bounds: as
// it hardly will the next time, it isn't tried again for a while.
type uncompiled struct {
	Failed
	For time.Duration
}

// startChild starts a child with an empty environment in an empty folder of
// its own, which goes with it.
func startChild(command *exec.Cmd, owner string) (*child, error) {
	folder, err := os.MkdirTemp("", "leafen-code-run-*")
	if err != nil {
		return nil, err
	}
	command.Env = []string{}
	command.Dir = folder
	words := &lastWords{}
	command.Stderr = words
	in, out, err := childstart.Start(command)
	if err != nil {
		_ = os.RemoveAll(folder)
		return nil, err
	}
	return &child{owner: owner, in: in, out: bufio.NewReader(out), pid: command.Process.Pid, words: words, loaded: map[string]bool{}, ends: func() {
		_ = command.Process.Kill()
		_ = in.Close()
		_ = command.Wait()
		_ = out.Close()
		_ = os.RemoveAll(folder)
	}}, nil
}

// end ends the process, whatever runs in it.
func (child *child) end() {
	child.ended.Do(func() {
		child.mu.Lock()
		child.gone = true
		child.mu.Unlock()
		child.ends()
	})
}

func (child *child) over() bool {
	child.mu.Lock()
	defer child.mu.Unlock()
	return child.gone
}

// cut ends the child during a run, for a reason that is then the run's
// answer: the first there is, and only as long as the run is on.
func (child *child) cut(run int64, why error) {
	child.mu.Lock()
	if child.running != run || child.why != nil {
		child.mu.Unlock()
		return
	}
	child.why = why
	child.mu.Unlock()
	child.end()
}

// memory is what the process holds of its own now, 0 where that can't be told.
func (child *child) memory() uint64 {
	if child.over() {
		return 0
	}
	return ownMemory(child.pid)
}

// run runs a job on the child, which is over where the run didn't end by itself.
func (child *child) run(ctx context.Context, job Job) (Ran, error) {
	child.mu.Lock()
	child.last++
	id := child.last
	child.running, child.compiles, child.held, child.why = id, false, 0, nil
	child.mu.Unlock()
	ran, err := child.carry(ctx, id, job)
	child.mu.Lock()
	child.running = 0
	why := child.why
	child.mu.Unlock()
	if err != nil && why != nil {
		// The pipe broke, for the child was ended.
		err = why
	}
	return ran, err
}

func (child *child) carry(ctx context.Context, id int64, job Job) (Ran, error) {
	defer context.AfterFunc(ctx, func() { child.cut(id, context.Cause(ctx)) })()
	frame := asked{ID: id, Module: job.Module, TimeMS: job.Time.Milliseconds(), MemoryMB: job.MemoryMB, AheadMS: job.ahead.Milliseconds(), Input: len(job.Input)}
	wasm := []byte(nil)
	if !child.loaded[job.Module] {
		var err error
		if wasm, err = job.Open(); err != nil {
			return Ran{}, err
		}
		if len(wasm) == 0 || len(wasm) > MaxModule {
			return Ran{}, Failed{Why: fmt.Sprintf("the module is %d bytes: one is 1 byte to %d MB", len(wasm), MaxModule>>20), Uncompiled: true}
		}
		if frame.Wasm = len(wasm); job.CompiledIn != nil {
			frame.CompiledIn = job.CompiledIn()
		}
	}
	stage := time.AfterFunc(startMost, func() { child.cut(id, errors.New("the child didn't start in time")) })
	defer func() { stage.Stop() }()
	most := uint64(job.MemoryMB)<<20 + beside
	defer child.watch(id, most)()
	if err := writeFrame(child.in, frame, wasm, job.Input); err != nil {
		return Ran{}, child.lost(most)
	}
	for {
		word := said{}
		if err := readFrame(child.out, &word); err != nil {
			return Ran{}, child.lost(most)
		}
		if word.ID != id {
			return Ran{}, child.lost(most)
		}
		stage.Stop()
		switch word.Word {
		case wordCompiles:
			child.compiling(true)
			stage = time.AfterFunc(compileMost, func() {
				child.cut(id, uncompiled{Failed{Why: fmt.Sprintf("the module takes longer than %d seconds to compile", compileMost/time.Second)}, lateFor})
			})
		case wordBegins:
			child.compiling(false)
			child.loaded[job.Module] = true
			stage = time.AfterFunc(job.Time+overrun, func() { child.cut(id, ErrPastTime) })
		case wordRan:
			output, err := readAfter(child.out, word.Output, MaxOutput)
			switch {
			case err != nil:
				return Ran{}, child.lost(most)
			case word.Memory:
				return Ran{}, ErrMemory
			case word.Failed != "" && child.isCompiling():
				return Ran{}, uncompiled{Failed{Why: word.Failed}, refusedFor}
			case word.Failed != "":
				return Ran{}, Failed{Why: word.Failed}
			}
			return Ran{Output: output, Took: time.Duration(word.TookMS) * time.Millisecond}, nil
		default:
			return Ran{}, child.lost(most)
		}
	}
}

func (child *child) compiling(does bool) {
	child.mu.Lock()
	defer child.mu.Unlock()
	child.compiles = does
}

func (child *child) isCompiling() bool {
	child.mu.Lock()
	defer child.mu.Unlock()
	return child.compiles
}

// watch looks at the child's memory as it works, and cuts the run once the
// child holds more than most.
func (child *child) watch(id int64, most uint64) (end func()) {
	done := make(chan struct{})
	go func() {
		look := time.NewTicker(watchEvery)
		defer look.Stop()
		for {
			select {
			case <-done:
				return
			case <-look.C:
			}
			now := child.memory()
			child.mu.Lock()
			child.held = max(child.held, now)
			child.mu.Unlock()
			if now > most {
				child.cut(id, child.pastMemory())
				return
			}
		}
	}()
	return func() { close(done) }
}

// pastMemory is what a run that held too much memory is answered.
func (child *child) pastMemory() error {
	if child.isCompiling() {
		return uncompiled{Failed{Why: "the module takes more memory to compile than one may"}, refusedFor}
	}
	return ErrMemory
}

// lastWords keeps the beginning of what the process writes to its standard
// error, which no module writes to: why it ended, where it couldn't go on.
type lastWords struct {
	mu   sync.Mutex
	kept []byte
}

func (words *lastWords) Write(piece []byte) (int, error) {
	words.mu.Lock()
	defer words.mu.Unlock()
	words.kept = append(words.kept, piece[:min(len(piece), 4096-len(words.kept))]...)
	return len(piece), nil
}

// noMemory says the process ended as the system gave it no more memory (narrow).
func (words *lastWords) noMemory() bool {
	words.mu.Lock()
	defer words.mu.Unlock()
	return bytes.Contains(words.kept, []byte("out of memory")) || bytes.Contains(words.kept, []byte("cannot allocate memory"))
}

// lost ends a child that can't be spoken with, and answers why. One that held
// much of what it may is one the system itself ended, at a bound of its own.
func (child *child) lost(most uint64) error {
	child.end()
	child.mu.Lock()
	held := child.held
	child.mu.Unlock()
	if held > most/2 || child.words.noMemory() {
		return child.pastMemory()
	}
	failed := Failed{Why: "the code ended the process it ran in"}
	if child.isCompiling() {
		return uncompiled{failed, refusedFor}
	}
	return failed
}
