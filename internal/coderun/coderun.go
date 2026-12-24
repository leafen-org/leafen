// Package coderun runs WebAssembly modules an app was given by others — a
// plugin of the app's own making, say — shut in. A module is a WASI program:
// it reads its standard input, writes its standard output and ends. It has a
// clock and random numbers and nothing else: no host function, file, folder,
// environment or address, and what it writes comes back as a value, for the
// app to decide on.
//
// No one read such a module before it runs, so nothing here rests on what it
// says of itself. It runs in a child process of the server's, started with an
// empty environment in an empty folder, on wazero with WASI alone. The server
// holds the child to its time and its memory from outside and ends the
// process where a module passes either; the next run starts another. A child
// runs the modules of one app only.
//
// One module runs at a time on a server, apart from the places the apps' own
// runs take: the run that asked for it holds one of those as it waits, and
// two that waited on each other's would never end.
//
// The package knows nothing of apps but their names. It keeps to the standard
// library, wazero, golang.org/x/sys and the package it starts its child with
// (internal/childstart).
package coderun

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"
)

const (
	// MaxModule is the largest module, and MaxInput and MaxOutput the most
	// one run reads and writes.
	MaxModule = 10 << 20
	MaxInput  = 1 << 20
	MaxOutput = 1 << 20
	// compileMost is the longest a module may take to compile: one of 9 MB
	// takes a small NAS six seconds on two cores, and twice that on one.
	compileMost = 20 * time.Second
	// startMost is the longest a child may take to start, on a busy server.
	startMost = 10 * time.Second
	// overrun is how long past its time a run's answer may still come.
	overrun = 50 * time.Millisecond
	// beside is the memory a child may hold beside its module's own: the
	// program itself, the compiler at work and the module's machine code.
	beside = 200 << 20
	// restsWith is the most memory a child keeps between runs, and restsOn how
	// many modules: one that holds more ends, and the next run starts anew.
	restsWith, restsOn = 100 << 20, 8
	// refusedFor is how long a module that doesn't compile isn't tried again,
	// and lateFor one that took too long to: a busy server may have been why.
	refusedFor, lateFor = time.Hour, 5 * time.Minute
	// watchEvery is how often a child's memory is looked at as it works.
	watchEvery = 10 * time.Millisecond
)

// Config is how a runner starts its child.
type Config struct {
	// Command makes the command that runs a child: the program started again
	// with the argument its entry runs RunChild for.
	Command func() (*exec.Cmd, error)
	// Wait is how long a run waits for its turn, whatever is ahead of it, before
	// it is answered ErrBusy (default 2 s).
	Wait time.Duration
	// Idle is how long a child rests before it ends (default a minute).
	Idle time.Duration
	// Ahead is how far ahead of the wall's the modules' clock is, as the apps'
	// own is where they are tried; nil for never.
	Ahead func() time.Duration
}

// Job is one run of a module.
type Job struct {
	// Owner is the app whose run it is, and Guest says someone with no account
	// set it going: those wait behind the others.
	Owner string
	Guest bool
	// Module names the module, the same name for the same bytes alone, and
	// Open reads them where the child hasn't got it.
	Module string
	Open   func() ([]byte, error)
	Input  []byte
	// Time is how long it may run, once it is compiled, and MemoryMB how much
	// memory of its own it may have.
	Time     time.Duration
	MemoryMB int
	// CompiledIn answers a folder of the server's own for this module's machine
	// code (Kept), asked for where the child hasn't got the module: it reads the
	// code back from there rather than compile it again. nil keeps nothing. The
	// module sees no files.
	CompiledIn func() string
	// ahead is how far its clock is put ahead (Config.Ahead).
	ahead time.Duration
}

// Ran is what a run wrote, and how long it took.
type Ran struct {
	Output []byte
	Took   time.Duration
}

var (
	// ErrBusy is a run whose turn didn't come in time.
	ErrBusy = errors.New("other code runs now")
	// ErrPastTime is a run its time ended.
	ErrPastTime = errors.New("the code ran past its time")
	// ErrMemory is a run that wanted more memory than it may have.
	ErrMemory = errors.New("the code wanted more memory than it may have")
)

// Failed is a module that isn't one this runs, or a run that ended badly, in
// words of the runtime's and the module's own.
type Failed struct {
	Why string
	// Uncompiled says the module never ran, as it doesn't compile.
	Uncompiled bool
}

func (failed Failed) Error() string { return failed.Why }

// Began says of a run's error that its module compiled and began, however it ended.
func Began(err error) bool {
	failed := Failed{}
	return err == nil || errors.Is(err, ErrPastTime) || errors.Is(err, ErrMemory) || errors.As(err, &failed) && !failed.Uncompiled
}

// Runner runs modules, one at a time.
type Runner struct {
	config Config
	turns  turns
	mu     sync.Mutex
	// resting is the child of the last run, until another app's or its rest is over.
	resting *child
	sweeper *time.Timer
	closed  bool
	// refused are the modules that didn't compile.
	refused map[string]refusal
}

// refusal is why a module isn't tried, until when.
type refusal struct {
	why   error
	until time.Time
}

// New makes a runner; it starts no child until a run needs one.
func New(config Config) *Runner {
	if config.Wait <= 0 {
		config.Wait = 2 * time.Second
	}
	if config.Idle <= 0 {
		config.Idle = time.Minute
	}
	return &Runner{config: config, refused: map[string]refusal{}}
}

// Run runs a module and answers what it wrote. As ctx ends so does the run,
// whether it waits, compiles or runs, its child with it.
func (runner *Runner) Run(ctx context.Context, job Job) (Ran, error) {
	if err := runner.refuses(job.Module); err != nil {
		return Ran{}, err
	}
	leave, err := runner.turns.take(ctx, job.Owner, job.Guest, runner.config.Wait)
	if err != nil {
		return Ran{}, err
	}
	defer leave()
	// The run before may have been of the same module.
	if err := runner.refuses(job.Module); err != nil {
		return Ran{}, err
	}
	child, err := runner.take(job.Owner)
	if err != nil {
		return Ran{}, err
	}
	if runner.config.Ahead != nil {
		job.ahead = runner.config.Ahead()
	}
	ran, err := child.run(ctx, job)
	if never := (uncompiled{}); errors.As(err, &never) {
		never.Uncompiled = true
		err = never.Failed
		runner.refuse(job.Module, err, never.For)
	}
	runner.rest(child)
	return ran, err
}

// refuses is why a module isn't tried now, nil where it is.
func (runner *Runner) refuses(module string) error {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	refused, is := runner.refused[module]
	if is && time.Now().After(refused.until) {
		delete(runner.refused, module)
		return nil
	}
	return refused.why
}

func (runner *Runner) refuse(module string, why error, most time.Duration) {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	for name, each := range runner.refused {
		if time.Now().After(each.until) {
			delete(runner.refused, name)
		}
	}
	runner.refused[module] = refusal{why: why, until: time.Now().Add(most)}
}

// take is the child that rests, where it ran this app's modules, or a new one.
// The caller has its turn.
func (runner *Runner) take(owner string) (*child, error) {
	runner.mu.Lock()
	resting, closed := runner.resting, runner.closed
	runner.resting = nil
	if runner.sweeper != nil {
		runner.sweeper.Stop()
	}
	runner.mu.Unlock()
	if closed {
		return nil, errors.New("the server stops")
	}
	if resting != nil {
		if resting.owner == owner && !resting.over() {
			return resting, nil
		}
		resting.end()
	}
	if runner.config.Command == nil {
		return nil, errors.New("there is no command to start a child with")
	}
	command, err := runner.config.Command()
	if err != nil {
		return nil, err
	}
	return startChild(command, owner)
}

// rest keeps a child for its app's next run, but one that holds too much.
func (runner *Runner) rest(child *child) {
	if child.over() {
		return
	}
	if len(child.loaded) > restsOn || child.memory() > restsWith {
		child.end()
		return
	}
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.closed {
		child.end()
		return
	}
	runner.resting = child
	runner.sweeper = time.AfterFunc(runner.config.Idle, func() {
		runner.mu.Lock()
		rested := runner.resting == child
		if rested {
			runner.resting = nil
		}
		runner.mu.Unlock()
		if rested {
			child.end()
		}
	})
}

// Close ends the child that rests; no run starts after it.
func (runner *Runner) Close() {
	runner.mu.Lock()
	resting := runner.resting
	runner.resting, runner.closed = nil, true
	runner.mu.Unlock()
	if resting != nil {
		resting.end()
	}
}
