// Package hostedjs runs JavaScript someone handed the server, shut in: one
// or more ES modules whose entry's default function is called with an input
// and answers with what it returns. The code runs in QuickJS, itself a
// WebAssembly module (quickjs/) that internal/appengine runs in a child
// process with no files, no network and no environment. All it reaches is
// what the caller gives it: one way out (Job.Fetch) and a log (Job.Log).
//
// It knows nothing of whose code it runs or what calls it: a caller that
// hosts another product's functions gives it an entry module of its own that
// names what those expect and calls them. It keeps nothing either — the
// code, its settings and its log are the caller's to keep — but the bytecode
// of the code it ran lately, in memory. It keeps to the standard library and
// the engine (internal/appengine).
package hostedjs

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
)

const (
	// MaxCode is the most code a job's modules hold together, and maxBytecode
	// what it may come to as bytecode: with an input beside it, what the
	// engine carries at once.
	MaxCode, maxBytecode = 8 << 20, 12 << 20
	// MaxInput is the largest input, and MaxOutput the largest answer.
	MaxInput, MaxOutput = 4 << 20, 4 << 20
	// MaxFetches is how many requests one run sends, MaxFetchBody the most
	// each sends and is answered. What the server holds of a run's at once is
	// far less than all of them together (outside.go).
	MaxFetches, MaxFetchBody = 200, 10 << 20
	// MaxRun is the longest a run may take.
	MaxRun = 60 * time.Second
	// memoryPages bounds a run's memory, 128 MB in pages of 64 KB.
	memoryPages = 2048
	// compileLimit bounds reading a job's modules, which runs nothing of them.
	compileLimit = 20 * time.Second
	// idle is how long a child rests before it ends: a new one compiles the
	// engine first, which on a small NAS takes longer than someone who
	// pressed a button waits.
	idle = 30 * time.Minute
)

// The engine (quickjs/build.sh makes it), and what the code finds of the
// web in it.
var (
	//go:embed quickjs/quickjs.wasm
	engine []byte
	//go:embed quickjs/web.js
	webModule []byte
	//go:embed quickjs/url.js
	urlModule []byte
	//go:embed quickjs/console.js
	consoleModule []byte
)

// own begins the names of the engine's own modules, which a job's may not take.
const own = "hosted:"

// Config is how a runner starts its children.
type Config struct {
	// Command makes the command that runs a child: the program started again
	// for appengine.RunChild (appengine.Config.Command).
	Command func() (*exec.Cmd, error)
	// Children is how many runs go at once (default 2), and PerOwner how many
	// of one owner's (default 2).
	Children, PerOwner int
	// Wait is how long a run waits for its turn before it is answered
	// ErrBusy (default 10 s): first for one of its owner's places, then for
	// one of all.
	Wait time.Duration
}

// Runner runs jobs, a few at once, each in an instance of its own.
type Runner struct {
	config   Config
	engine   *appengine.Engine
	compiled compiled
	// places holds a place for each run going. Only with one is a job's code
	// read, so the runs waiting hold none of theirs.
	places chan struct{}
	mu     sync.Mutex
	owners map[string]*owner
}

// owner is the places one owner's runs take.
type owner struct {
	places chan struct{}
	users  int
}

// New makes a runner; it starts no child until a job needs one.
func New(config Config) *Runner {
	if config.Children <= 0 {
		config.Children = 2
	}
	if config.PerOwner <= 0 {
		config.PerOwner = 2
	}
	if config.Wait <= 0 {
		config.Wait = 10 * time.Second
	}
	return &Runner{config: config, owners: map[string]*owner{}, places: make(chan struct{}, config.Children),
		engine: appengine.New(appengine.Config{Command: config.Command, Children: config.Children, Wait: config.Wait, Idle: idle})}
}

// Close ends the runner's children, each as its run ends; nothing runs after it.
func (runner *Runner) Close() { runner.engine.Close() }

// Module is one ES module of a job.
type Module struct {
	// Name is what the job's other modules import it by.
	Name string
	// Code answers the code, once the run's turn came. The runner knows code
	// it read lately by the code itself, so that no one's word for what it is
	// — a digest an app gives of itself — has another's code run for it.
	Code func() ([]byte, error)
}

// Job is one run: the entry module's default function, called with the input.
type Job struct {
	Modules []Module
	Entry   string
	Input   json.RawMessage
	// Owner is whose run it is, for one's many not to take every place.
	Owner string
	// Limit is how long it may run (default 10 s, at most MaxRun). Waiting
	// for its turn and starting the engine aren't counted.
	Limit time.Duration
	// Fetch answers each request the code sends, several at once where it
	// sends them so; ctx ends with the run, and as the code gives one up.
	// What it refuses, its error says to the code. nil refuses them all.
	//
	// The runner looks at nothing of where a request goes: Fetch is all that
	// stands between someone's code and the network the server is in, and
	// has to keep it there. It has to
	//
	//   - let through only the hosts the code's owner may reach, by https,
	//     and look again at each redirect, as at a new request;
	//   - refuse addresses inside — loopback, private, link-local, a cloud's
	//     metadata service — by the address it connects to, not only by the
	//     name, as a name may answer another address the second time;
	//   - take the Host header, and those of the connection itself, from the
	//     address and not from the code, send nothing of the server's own to
	//     sign in with, and leave what the code signs in with behind as a
	//     redirect goes to another host;
	//   - and, where it answers a request in the server itself rather than
	//     send it, do so as the code's owner and by what they may do.
	Fetch func(ctx context.Context, request Request) (Response, error)
	// Log takes what the code says on its console, a line each, by level:
	// debug, info, warn or error. It is called from the run, one at a time.
	Log func(level, text string)
}

// Request is a request the code sends.
type Request struct {
	Method, URL string
	Header      http.Header
	Body        []byte
}

// Response is what it was answered. URL is where the answer came from, after
// any redirects ("" for the request's own address).
type Response struct {
	Status int
	Header http.Header
	// Body is read as there is room for it, to MaxFetchBody at most — past
	// it the request fails —, and closed. nil is none.
	Body io.ReadCloser
	URL  string
}

// Failed is a run that ended in an error of the code's: what was thrown, as
// it words itself ("TypeError: …"), and where.
type Failed struct{ Message, Stack string }

func (failed Failed) Error() string { return failed.Message }

// ErrBusy is a run whose turn didn't come in time.
var ErrBusy = appengine.ErrBusy

// ErrTimedOut is a run its time ended.
var ErrTimedOut = errors.New("the code ran past its time")

// Run runs a job and answers what its entry returned, as JSON (null for
// nothing). The code's own errors are Failed; a run past its time is
// ErrTimedOut, though what it asked for until then is done. Once ctx ends so
// does the run, as it next waits, sends or logs something; code that only
// reckons goes on to its limit.
func (runner *Runner) Run(ctx context.Context, job Job) (json.RawMessage, error) {
	if len(job.Input) > MaxInput {
		return nil, fmt.Errorf("the input is larger than %d MB", MaxInput>>20)
	}
	if len(job.Input) == 0 {
		job.Input = json.RawMessage("null")
	}
	if job.Limit <= 0 {
		job.Limit = 10 * time.Second
	}
	job.Limit = min(job.Limit, MaxRun)
	leave, err := runner.turn(ctx, &job.Owner)
	if err != nil {
		return nil, err
	}
	defer leave()
	modules, err := runner.bytecode(ctx, job.Modules)
	if err != nil {
		return nil, err
	}
	run := newOutside(ctx, job)
	defer run.end()
	output, err := runner.engine.Run(ctx, appengine.Call{Module: engineDigest(), Open: openEngine, Function: "run",
		Input: pack(append([][]byte{[]byte(job.Entry), job.Input}, modules...)...), Hosts: map[string]appengine.HostFunc{"hosted": run.answer},
		MaxHostCalls: -1, Timeout: job.Limit, MemoryPages: memoryPages, MaxOutput: MaxOutput})
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return output, reason(err)
}

// Check reads modules as a run would, running nothing of them: that each is
// an ES module and imports only the others. What is wrong with the code is
// Failed.
func (runner *Runner) Check(ctx context.Context, modules []Module) error {
	leave, err := runner.turn(ctx, nil)
	if err != nil {
		return err
	}
	defer leave()
	_, err = runner.bytecode(ctx, modules)
	return err
}

// turn waits for one of the owner's places, where the job has one, and then
// for one of all, within the runner's wait for the two.
func (runner *Runner) turn(ctx context.Context, name *string) (leave func(), err error) {
	came := time.Now()
	out := func() {}
	if name != nil {
		if out, err = runner.ownersTurn(ctx, *name); err != nil {
			return nil, err
		}
	}
	if err := runner.engine.Take(ctx, runner.places, max(runner.config.Wait-time.Since(came), time.Millisecond)); err != nil {
		out()
		return nil, err
	}
	return func() { <-runner.places; out() }, nil
}

func (runner *Runner) ownersTurn(ctx context.Context, name string) (leave func(), err error) {
	runner.mu.Lock()
	whose := runner.owners[name]
	if whose == nil {
		whose = &owner{places: make(chan struct{}, runner.config.PerOwner)}
		runner.owners[name] = whose
	}
	whose.users++
	runner.mu.Unlock()
	gone := func() {
		runner.mu.Lock()
		defer runner.mu.Unlock()
		if whose.users--; whose.users == 0 {
			delete(runner.owners, name)
		}
	}
	if err := runner.engine.Take(ctx, whose.places, runner.config.Wait); err != nil {
		gone()
		return nil, err
	}
	return func() { <-whose.places; gone() }, nil
}

// reason is a call's failure as the runner says it.
func reason(err error) error {
	var refusal appengine.Refusal
	var past appengine.PastLimit
	switch {
	case errors.As(err, &past):
		return ErrTimedOut
	case errors.As(err, &refusal):
		// What was thrown, then where, apart by a unit separator (quickjs/hosted.c).
		message, stack, _ := strings.Cut(refusal.Reason, "\x1f")
		return Failed{Message: message, Stack: strings.TrimRight(stack, "\n")}
	}
	return err
}
