package appengine

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Config is how an engine starts its children.
type Config struct {
	// Command makes the command that runs a child: this program started
	// again with the argument its entry runs RunChild for. The engine gives
	// it an empty environment and an empty folder of its own (StartChild).
	Command func() (*exec.Cmd, error)
	// Children is how many children run calls at once (default 2): a call
	// waits for a free one, so one slow app holds one child, not all. It is
	// the most: on a server that plans for less memory, Plan sizes the
	// engine down to as few as Least.
	Children int
	// Least is the fewest children Plan leaves the engine; without it the
	// engine runs Children whatever the memory.
	Least int
	// Readers are how many children more run calls that only read
	// (Call.Reads), beside Children: a call that changes something never
	// waits behind them, nor they behind it. Plan leaves a small server
	// fewer; with FewReaders of them or less, down to none, reading calls
	// take one of either, whichever comes first.
	Readers int
	// Called are how many children more run the calls another call waits for
	// (Call.Called), at least one whatever the memory: a call that waits for
	// one holds a child itself, and with places of their own these always end.
	Called int
	// Spare are how many children more run the calls of owners who have none
	// under way while one other owner's calls hold every place (spare.go), on
	// a server that plans for SparePlanned or more.
	Spare int
	// Wait is how long a call waits for a free child before it is answered
	// that the engine is busy (ErrBusy; default 10 s).
	Wait time.Duration
	// Idle is how long a child rests between calls before it ends, and the
	// modules it compiled with it (default 5 minutes).
	Idle time.Duration
	// Ahead is how far ahead of the wall's the clock the modules read is, for
	// a server apps are tried on; nil for never.
	Ahead func() time.Duration
}

// FewReaders is how many Readers are too few for reading calls to keep to.
const FewReaders = 2

// ErrBusy is a call no child came free for in time.
var ErrBusy = errors.New("every app engine is busy")

// HostFunc answers a module's host call with its payload. An error is a
// refusal the module sees as {"error": "…"} and may handle, unless EndRun
// made it one that ends the run. ctx ends once the run's time is up.
type HostFunc func(ctx context.Context, payload []byte) ([]byte, error)

// Call is one run of a module's function.
type Call struct {
	// Wasm is the module, which the engine names by its digest. A caller
	// that has a name for its bytes already gives Module instead, and Open,
	// which reads them only when the child hasn't got the module.
	Wasm     []byte
	Module   string
	Open     func() ([]byte, error)
	Function string
	Input    []byte
	// Hosts are the host functions the module may call, by name; a module
	// that imports any other doesn't load.
	Hosts map[string]HostFunc
	// Unknown answers the platform's functions a module imports that Hosts
	// hasn't, by their name, so a module made for a later Leafen loads
	// (imports.go); nil where such a module doesn't.
	Unknown func(ctx context.Context, name string) []byte
	// Printed hears what the module prints as it does, for whoever makes it;
	// nil where that goes nowhere, as it may hold what people typed (printed.go).
	Printed func(said []byte)
	// MaxHostCalls bounds the host calls of one run (default 200); past it
	// the run ends. Below zero the engine keeps no count: the caller bounds
	// them in its host functions, ending the run with EndRun.
	MaxHostCalls int
	// Timeout bounds the run (default 10 s, at most 60 s, or MaxLongCall
	// for a long one).
	Timeout time.Duration
	// Long is a long call, such as a worker that runs beside the server for
	// a while: it may run up to MaxLongCall, and ends, its child with it, as
	// the ctx it is run with ends.
	Long bool
	// Reads says the call only reads: it takes one of Config.Readers'
	// places, or another where the engine has none.
	Reads bool
	// Called says another call under way waits for this one: it takes one of
	// Config.Called's places. The caller sees that it waits for no call itself.
	Called bool
	// Owner is whose call this is, an app's name, for the engine to tell one
	// owner's calls from another's (spare.go).
	Owner string
	// Unhurried says no one waits for the call at a screen: it takes no spare
	// child.
	Unhurried bool
	// Until, where set, is when the call's time is over whatever Timeout
	// says; one that comes by its child past it isn't run (ErrBusy).
	Until time.Time
	// Resident names an instance the child keeps for the next call with the
	// same name on it, with the same module, memory and host functions,
	// rather than one made for each call; a call that fails ends it.
	Resident string
	// MemoryPages bounds the module's memory in 64 KiB pages (default 1024).
	MemoryPages uint32
	// MaxOutput bounds the run's output (default 4 MiB).
	MaxOutput int
	// CompiledIn is a folder of the server's own where a child keeps the
	// machine code the module compiles to, and the next child started for
	// it reads it back rather than compiling the module again: a module of
	// a few megabytes takes a small server's core seconds to compile. The
	// code is kept by the module's digest and the runtime's version, so
	// another module or runtime compiles anew. Only the child's own side
	// reads and writes it; the module sees no files. Empty keeps nothing.
	// A caller gives each app a folder of its own.
	CompiledIn string
	// Ready is asked once the call has its child, the last it waits for: a
	// caller whose call may have waited long says whether it still stands.
	// Its error is the call's, the function never called.
	Ready func(ctx context.Context) error
	// load has the child take the module in and run nothing (spare.go, making.go).
	load bool
	// up is told, once or more, that the module runs, compiled (Engine.run).
	up func()
}

// Engine runs calls in a few children. One starts as a call needs it and
// none is free, and ends once it has rested a while: a server whose apps are
// used now and then keeps one, or none, and a busy one as many as it may.
type Engine struct {
	config Config
	// places holds a place for each call running, readers one for each that
	// only reads, and called one for each another call waits for; Plan may make them anew, and a call gives its place
	// back where it took it.
	places, readers, called atomic.Pointer[chan struct{}]
	// owners tells who holds the places, and spares the children besides.
	owners owners
	mu     sync.Mutex
	// resting are the children no call runs on, the one used last at the end.
	resting []restingChild
	sweeper *time.Timer
	closed  bool
	// starting counts the calls whose child compiles their module, and upAt
	// is when the last of those began to run.
	starting int
	upAt     time.Time
}

type restingChild struct {
	child *Child
	since time.Time
}

// New makes an engine; it starts no child until a call needs one.
func New(config Config) *Engine {
	if config.Children <= 0 {
		config.Children = 2
	}
	if config.Wait <= 0 {
		config.Wait = 10 * time.Second
	}
	if config.Idle <= 0 {
		config.Idle = 5 * time.Minute
	}
	engine := &Engine{config: config}
	for places, most := range map[*atomic.Pointer[chan struct{}]]int{&engine.places: config.Children, &engine.readers: config.Readers, &engine.called: config.Called} {
		made := make(chan struct{}, most)
		places.Store(&made)
	}
	engine.owners.size(config.Spare)
	return engine
}

// Plan sizes the engine for a server that plans for planned bytes of memory
// (Children), between Config.Least and Config.Children, and answers how many
// children it runs at once now. Calls under way keep their places.
func (engine *Engine) Plan(planned int64) int {
	if engine.config.Least <= 0 {
		return engine.Children()
	}
	children := Children(planned, engine.config.Children, engine.config.Least)
	engine.mu.Lock()
	defer engine.mu.Unlock()
	resize(&engine.places, children)
	resize(&engine.readers, Children(planned, engine.config.Readers, 0))
	resize(&engine.called, Children(planned, engine.config.Called, min(engine.config.Called, 1)))
	if planned > 0 && planned < SparePlanned {
		engine.owners.size(0)
	} else {
		engine.owners.size(engine.config.Spare)
	}
	return children
}

// resize makes places anew where they are to be another number.
func resize(places *atomic.Pointer[chan struct{}], most int) {
	if cap(*places.Load()) != most {
		made := make(chan struct{}, most)
		places.Store(&made)
	}
}

// Children is how many children the engine runs calls in at once.
func (engine *Engine) Children() int { return cap(*engine.places.Load()) }

// Readers is how many children more run calls that only read.
func (engine *Engine) Readers() int { return cap(*engine.readers.Load()) }

// placesFor are the places a call takes one of, of the one kind or the other.
func (engine *Engine) placesFor(call Call) (places, others chan struct{}) {
	switch readers := *engine.readers.Load(); {
	case call.Called:
		return *engine.called.Load(), nil
	case call.Reads && cap(readers) > FewReaders:
		return readers, nil
	case call.Reads && cap(readers) > 0:
		return readers, *engine.places.Load()
	}
	return *engine.places.Load(), nil
}

// Run runs a call and answers its output. A Refusal is the module's own
// reason; a PastLimit is a run its time ended. It waits for a free child
// while ctx lasts, Config.Wait at most (ErrBusy; Take). The call's time holds
// its host calls too: each gets a context that ends with it, counted from the
// first, as compiling the module comes before and isn't the call's time.
func (engine *Engine) Run(ctx context.Context, call Call) ([]byte, error) {
	output, others, err := engine.run(ctx, call, true)
	if others == nil {
		return output, err
	}
	// Once: where the code isn't there then after all — the disk is full — it compiles it itself.
	if err := awaits(ctx, others, call.Until); err != nil {
		return nil, err
	}
	output, _, err = engine.run(ctx, call, false)
	return output, err
}

// run is Run, but for a call that may wait (waits) and whose module another
// child compiles now: it runs nothing then, and answers what closes as that is
// done (making.go).
func (engine *Engine) run(ctx context.Context, call Call, waits bool) (output []byte, others <-chan struct{}, err error) {
	leave, err := engine.takePlace(ctx, call)
	if err != nil {
		return nil, nil, err
	}
	defer leave()
	key := moduleKey(callFrame(call))
	child, err := engine.take(key)
	if err != nil {
		return nil, nil, err
	}
	call.up = func() {}
	if !child.loaded[key] {
		// Where it needn't compile, none is waited for.
		made, others := makes(call)
		if others != nil && waits {
			engine.rest(child)
			return nil, others, nil
		}
		up := engine.compiles()
		call.up = func() {
			up()
			if made != nil {
				made(true)
			}
		}
		defer func() {
			up()
			if made != nil {
				made(err == nil)
			}
		}()
	}
	if call.Ready != nil {
		if err := call.Ready(ctx); err != nil {
			engine.rest(child)
			return nil, nil, err
		}
	}
	if !call.Until.IsZero() {
		left := time.Until(call.Until)
		if left <= 0 {
			engine.rest(child)
			return nil, nil, ErrBusy
		}
		if call.Timeout <= 0 {
			call.Timeout = 10 * time.Second
		}
		call.Timeout = min(call.Timeout, left)
	}
	call.Hosts = hostsWithin(call, call.up)
	output, err = child.Run(ctx, call)
	engine.rest(child)
	return output, nil, err
}

// Take takes one of some places — the engine's children, or those an app
// keeps for its own calls — while ctx lasts, and answers ErrBusy when none
// came free in busy. A module just sent to a child compiles before its first
// call: a moment on a computer, seconds on a small NAS, longer while the
// server itself starts. No call ends meanwhile, so that time isn't counted:
// busy is counted anew from when the modules that were compiling run, and a
// server's first calls wait a little longer and are answered.
func (engine *Engine) Take(ctx context.Context, places chan struct{}, busy time.Duration) error {
	_, err := engine.TakeOne(ctx, places, nil, busy)
	return err
}

// TakeOne is Take of a place of either kind, the first that comes free; it
// answers how to give it back. others is nil for one kind alone.
func (engine *Engine) TakeOne(ctx context.Context, places, others chan struct{}, busy time.Duration) (leave func(), err error) {
	taken, err := engine.takeOne(ctx, places, others, busy, nil)
	if err != nil {
		return nil, err
	}
	return func() { <-taken }, nil
}

// takeOne is TakeOne of a spare child's place too, where besides says there
// is one for the call: it answers those places, or nil, and what closes once
// that may be otherwise. It answers the places it took one of.
func (engine *Engine) takeOne(
	ctx context.Context, places, others chan struct{}, busy time.Duration, besides func() (spares chan struct{}, otherwise <-chan struct{}),
) (chan struct{}, error) {
	came, waited := time.Now(), time.NewTimer(busy)
	defer waited.Stop()
	for {
		var spares chan struct{}
		var otherwise <-chan struct{}
		if besides != nil {
			spares, otherwise = besides()
		}
		select {
		case places <- struct{}{}:
			return places, nil
		case others <- struct{}{}:
			return others, nil
		case spares <- struct{}{}:
			return spares, nil
		case <-otherwise:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-waited.C:
			left := engine.patience(came, busy)
			if left <= 0 {
				return nil, ErrBusy
			}
			waited.Reset(left)
		}
	}
}

// WaitedOut says a call that came then has waited busy for its place, as
// Take counts it: the time a child takes to compile its module aside.
func (engine *Engine) WaitedOut(came time.Time, busy time.Duration) bool {
	return engine.patience(came, busy) <= 0
}

// patience is how long a call that came then still waits for its place.
func (engine *Engine) patience(came time.Time, busy time.Duration) time.Duration {
	engine.mu.Lock()
	defer engine.mu.Unlock()
	from := came
	switch {
	case engine.starting > 0:
		from = time.Now()
	case engine.upAt.After(came):
		from = engine.upAt
	}
	until, most := from.Add(busy), came.Add(compileLimit+busy)
	if until.After(most) {
		until = most
	}
	return time.Until(until)
}

// compiles counts a call whose child compiles its module; what it answers is
// called as the module runs, at its first host call or its end.
func (engine *Engine) compiles() (up func()) {
	engine.mu.Lock()
	engine.starting++
	engine.mu.Unlock()
	return sync.OnceFunc(func() {
		engine.mu.Lock()
		defer engine.mu.Unlock()
		engine.starting--
		engine.upAt = time.Now()
	})
}

// hostsWithin are a call's host functions, each run within what is left of
// the call's time; the first says the module is up.
func hostsWithin(call Call, up func()) map[string]HostFunc {
	timeout := call.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	began := time.Time{}
	hosts := make(map[string]HostFunc, len(call.Hosts))
	for name, host := range call.Hosts {
		hosts[name] = func(ctx context.Context, payload []byte) ([]byte, error) {
			under := ctx
			of, is := ctx.Value(longerKey{}).(*longer)
			if began.IsZero() {
				up()
				if began = time.Now(); is {
					// As the module itself counts: from its start, not from this.
					began = of.until(0).Add(-timeout)
				}
			}
			if is && !call.Long {
				under = of.under
				ctx = withLonger(ctx, under, func(lasts time.Duration) time.Time {
					if !call.Until.IsZero() {
						lasts = min(lasts, call.Until.Sub(began))
					}
					if lasts > timeout {
						timeout = lasts
						of.until(lasts)
					}
					return began.Add(timeout)
				})
			}
			ctx, cancel := context.WithDeadline(ctx, began.Add(timeout))
			defer cancel()
			return host(ctx, payload)
		}
	}
	return hosts
}

// take takes a resting child — one that has the module, else the one used
// last — or starts one when none rests.
func (engine *Engine) take(key string) (*Child, error) {
	engine.mu.Lock()
	if engine.closed {
		engine.mu.Unlock()
		return nil, ErrStopped
	}
	if last := len(engine.resting) - 1; last >= 0 {
		chosen := last
		for index := last; index >= 0; index-- {
			if engine.resting[index].child.loaded[key] {
				chosen = index
				break
			}
		}
		child := engine.resting[chosen].child
		engine.resting = slices.Delete(engine.resting, chosen, chosen+1)
		engine.mu.Unlock()
		return child, nil
	}
	engine.mu.Unlock()
	return engine.start()
}

// rest puts a child back after its call; one that stopped is let go.
func (engine *Engine) rest(child *Child) {
	if child.Stopped() {
		return
	}
	engine.mu.Lock()
	defer engine.mu.Unlock()
	if engine.closed {
		child.Stop()
		return
	}
	engine.resting = append(engine.resting, restingChild{child: child, since: time.Now()})
	if engine.sweeper == nil {
		engine.sweeper = time.AfterFunc(engine.config.Idle, engine.sweep)
	}
}

// sweep ends the children that rested past Config.Idle, and looks again when
// the next one will have.
func (engine *Engine) sweep() {
	engine.mu.Lock()
	ended := []*Child{}
	now := time.Now()
	engine.resting = slices.DeleteFunc(engine.resting, func(each restingChild) bool {
		if now.Sub(each.since) < engine.config.Idle {
			return false
		}
		ended = append(ended, each.child)
		return true
	})
	engine.sweeper = nil
	if len(engine.resting) > 0 && !engine.closed {
		engine.sweeper = time.AfterFunc(engine.resting[0].since.Add(engine.config.Idle).Sub(now)+time.Millisecond, engine.sweep)
	}
	engine.mu.Unlock()
	for _, child := range ended {
		child.Stop()
	}
}

// start starts a child with an empty environment in an empty folder.
func (engine *Engine) start() (*Child, error) {
	if engine.config.Command == nil {
		return nil, errors.New("the engine has no command to start its child with")
	}
	command, err := engine.config.Command()
	if err != nil {
		return nil, err
	}
	child, err := StartChild(command)
	if err == nil {
		child.ahead = engine.config.Ahead
	}
	return child, err
}

// Close ends the engine's resting children, and each one a call runs on as
// the call ends; no call runs after it.
func (engine *Engine) Close() {
	engine.mu.Lock()
	engine.closed = true
	resting := engine.resting
	engine.resting = nil
	if engine.sweeper != nil {
		engine.sweeper.Stop()
	}
	engine.mu.Unlock()
	for _, each := range resting {
		each.child.Stop()
	}
}
