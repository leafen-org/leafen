//go:build !leafen_noapps

package app

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/commandline"
)

// The parent's side of app workers (docs/app-platform.md 11·15): a few warm
// worker processes per app, each running one call at a time, ended after
// five idle minutes or when a call doesn't come back in time. Apps share a
// small number of calls at once, so the server's own work stays ahead. Each
// worker is a child of the apps' engine (internal/appengine), which runs the
// module shut in and carries each call to it and its host calls back; this
// pool decides which worker runs which app's call, and when.

const (
	appWorkerIdle      = 5 * time.Minute
	appWorkerMaxOutput = 1 << 20
)

// appWorkerLimitSet bounds workers on a platform: calls per app and in all
// at once, each call's memory in 64 KB pages (unless its worker declares
// more, up to the most a call may have), and long-running workers at once
// (none where workers run inside the server).
type appWorkerLimitSet struct {
	perApp, atOnce              int
	memoryPages, maxMemoryPages uint32
	longRuns                    int
}

var (
	errAppWorkerBusy = errors.New("the app's workers are busy")
	// errAppWorkerHalted is a call an emergency stop ended, or one that still
	// waited for a worker as the app was stopped, and never ran.
	errAppWorkerHalted = errors.New("ended as the app was stopped")
	// errAppWorkerStopped wraps a worker that went away mid-call.
	errAppWorkerStopped = appengine.ErrStopped
)

// appWorkerRefusal is a call the module ended with a reason of its own
// (leafen.Fail): the app's words for the person, such as "open the Vault
// app in an organization", which its screen and an agent are given
// (2026-10-14: every refusal reached them as "The action failed."). A
// trap, an exit or the memory passing are the call's failure, whose words
// stay in the run's record.
type appWorkerRefusal = appengine.Refusal

// appWorkerPastLimit is a call its time ended. The person and the app learn
// that much, none of what it was doing (2026-11-04: it read "The action
// failed.").
type appWorkerPastLimit = appengine.PastLimit

// appWorkerRefusalText is a refusal's reason as it is shown: one line, at
// most 500 characters.
func appWorkerRefusalText(err error) (string, bool) {
	var refusal appWorkerRefusal
	if !errors.As(err, &refusal) {
		return "", false
	}
	text := strings.Join(strings.Fields(refusal.Reason), " ")
	if runes := []rune(text); len(runes) > 500 {
		text = string(runes[:500])
	}
	return text, text != ""
}

var (
	// appWorkerStart starts one worker, as a process of its own or, where
	// the platform has none to give, inside the server; checks replace it.
	appWorkerStart = defaultAppWorkerStart
)

// appWorkerConn is one worker: the engine's child, and when the pool last
// gave it back.
type appWorkerConn struct {
	child *appengine.Child
	used  time.Time
	// tenancy is the organization of the call it runs, "" while it runs none,
	// and halted what ended that call: an emergency stop, or the app turned
	// off there.
	tenancy string
	halted  error
	// end ends what the call it runs waits for from outside.
	end context.CancelFunc
	// starting is set until it runs its first call (app_platform_worker_start.go).
	starting bool
}

// stop ends the worker, failing the call it runs; it may be called again.
func (conn *appWorkerConn) stop() { conn.child.Stop() }

type appWorkerPool struct {
	mu      sync.Mutex
	idle    map[string][]*appWorkerConn
	busy    map[string]map[*appWorkerConn]bool
	running map[string]int
	// atOnce are the server's places for calls, as many as the memory the
	// server plans for gives (placesAtOnce), made as the first call comes.
	atOnce chan struct{}
	sized  sync.Once
	nextID int64
	// waiting are the calls of each app waiting for one of its workers, in
	// the order they came.
	waiting map[string][]int64
	// starting counts each app's workers that are starting, and placing its
	// calls waiting for one of the server's places (app_platform_worker_start.go).
	starting, placing map[string]int
	// halts counts each app's emergency stops, and the times it was turned off
	// in each organization: a call that came before one doesn't start after it.
	halts map[string]int
}

var appWorkers = &appWorkerPool{idle: map[string][]*appWorkerConn{}, busy: map[string]map[*appWorkerConn]bool{}, running: map[string]int{},
	waiting: map[string][]int64{}, halts: map[string]int{},
	starting: map[string]int{}, placing: map[string]int{}}

func init() {
	appEmergencyCleanups = append(appEmergencyCleanups, appWorkers.halt)
}

// startAppWorkerProcess starts a worker as `leafen app-worker`, the
// engine's child (RunAppWorker), with an empty environment in an empty
// folder. The engine starts it as the file reader is (childstart): the
// desktop app's window program shows no busy pointer while it starts.
func startAppWorkerProcess() (*appWorkerConn, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	command := exec.Command(executable, "app-worker")
	commandline.NoConsoleWindow(command)
	child, err := appengine.StartChild(command)
	if err != nil {
		return nil, err
	}
	return &appWorkerConn{child: child}, nil
}

// startAppWorkerInProcess serves a worker inside the server: the same calls
// over pipes, in wazero's sandbox, without a process of its own.
func startAppWorkerInProcess() (*appWorkerConn, error) {
	fromChild, childOut := io.Pipe()
	childIn, toChild := io.Pipe()
	go func() {
		// A worker that panics fails its call: its pipe closes.
		runGuarded(nil, "app worker in the server", func() { appengine.Serve(childIn, childOut) })
		_ = childOut.Close()
	}()
	return &appWorkerConn{child: appengine.NewChild(toChild, fromChild, func() {
		_ = toChild.Close()
		_ = childIn.Close()
		_ = fromChild.Close()
	})}, nil
}

type appWorkerCall struct {
	InstallID string
	// Tenancy is the organization the call is for, "" for none.
	Tenancy  string
	Wasm     []byte
	Function string
	Input    []byte
	Timeout  time.Duration
	// MemoryPages is the call's memory in 64 KB pages; 0 is the platform's.
	MemoryPages uint32
	// Long is a long-running worker's call (app_platform_long_runs.go).
	Long bool
	// Resident names an instance the worker keeps for the next such call.
	Resident string
	// MaxOutput is the most the call may answer; 0 is the platform's.
	MaxOutput int
	// CompiledIn is the folder the app's compiled code is kept in
	// (appCompiledCodeIn).
	CompiledIn string
	// Ready is asked once the call has its places: it may have waited for
	// them, and its error is the call's, the function never called.
	Ready func() error
}

// The host functions a module may call, each answered by the parent.
var appWorkerHostFunctions = []string{"leafen_log", "leafen_api", "leafen_relay", "leafen_tenancies", "leafen_kv", "leafen_notify", "leafen_files_join",
	"leafen_socket_open", "leafen_socket_write", "leafen_socket_read", "leafen_socket_close", "leafen_wait", "leafen_room_next", "leafen_room_send"}

// appWorkerHosts are those host functions for one run, each answered by
// host. The parent's refusal (no workspace for the organization, a request
// it doesn't take, the native API's error) reaches the module as
// {"error": "…"}, which each SDK gives as an error; the run's bounds passed
// (its host calls) end the run.
func appWorkerHosts(host appWorkerAnswers) map[string]appengine.HostFunc {
	hosts := map[string]appengine.HostFunc{}
	for _, name := range appWorkerHostFunctions {
		hosts[name] = func(ctx context.Context, payload []byte) ([]byte, error) {
			result, err := answerAppWorkerHost(ctx, host, name, payload)
			if bound := appRunBoundError(""); errors.As(err, &bound) {
				return nil, appengine.EndRun(err)
			}
			return result, err
		}
	}
	return hosts
}

// call runs one function on a worker of the app, answering its host calls
// with host; a worker that breaks or runs past its time is ended.
func (pool *appWorkerPool) call(ctx context.Context, call appWorkerCall, host appWorkerAnswers) ([]byte, error) {
	pool.mu.Lock()
	halts := pool.haltsOf(call)
	pool.mu.Unlock()
	if err := pool.reserve(ctx, call, halts); err != nil {
		return nil, err
	}
	if err := pool.place(ctx, call.InstallID); err != nil {
		pool.unreserve(call.InstallID)
		return nil, err
	}
	defer func() { <-pool.placesAtOnce() }()
	// A call waiting when the app's emergency stop came doesn't start once a
	// worker is free (2026-11-03 audit: two waiting calls ran their whole
	// time after it).
	pool.mu.Lock()
	halted := pool.haltsOf(call).since(halts)
	pool.mu.Unlock()
	if halted != nil {
		pool.unreserve(call.InstallID)
		return nil, halted
	}
	if call.Ready != nil {
		if err := call.Ready(); err != nil {
			pool.unreserve(call.InstallID)
			return nil, err
		}
	}
	conn, err := pool.take(call.InstallID)
	if err != nil {
		return nil, err
	}
	// The app's place comes back however the call ends.
	defer pool.give(call.InstallID, conn)
	defer pool.up(call.InstallID, conn)
	// One halted since, before this worker was known to run the call.
	pool.mu.Lock()
	conn.tenancy, conn.halted = call.Tenancy, pool.haltsOf(call).since(halts)
	halted = conn.halted
	pool.mu.Unlock()
	if halted != nil {
		return nil, halted
	}
	output, err := pool.exchange(conn, call, func(ctx context.Context, name string, payload []byte) ([]byte, error) {
		// A module that calls the server runs: its compiling is behind it.
		pool.up(call.InstallID, conn)
		return host(ctx, name, payload)
	})
	pool.mu.Lock()
	halted = conn.halted
	pool.mu.Unlock()
	if halted != nil {
		return nil, halted
	}
	return output, err
}

// appWorkerSlotWait is how long a call waits for one of its app's workers:
// a drive's requests come several at once, and the app is slowed rather
// than refused (docs/app-platform.md 15; 2026-10-18: a third request
// failed at once while two ran). It counts from when the app's workers are up
// (app_platform_worker_start.go).
const appWorkerSlotWait = 10 * time.Second

// reserve takes one of the app's calls at once, waiting in turn for one to
// end first when they are all taken; the app's place is taken before the
// server's, so an app waiting holds none of the server's places. A wait the
// app's emergency stop reaches, or its being turned off, ends with it.
func (pool *appWorkerPool) reserve(ctx context.Context, call appWorkerCall, halts appWorkerHalts) error {
	installID := call.InstallID
	patience, ticket := pool.patience(installID, appWorkerSlotWait), int64(0)
	leave := func() {
		waiting := slices.DeleteFunc(pool.waiting[installID], func(each int64) bool { return each == ticket })
		if len(waiting) == 0 {
			delete(pool.waiting, installID)
		} else {
			pool.waiting[installID] = waiting
		}
	}
	for {
		pool.mu.Lock()
		if halted := pool.haltsOf(call).since(halts); halted != nil {
			leave()
			pool.mu.Unlock()
			return halted
		}
		waiting := pool.waiting[installID]
		if pool.running[installID] < appWorkerLimits.perApp && (len(waiting) == 0 || waiting[0] == ticket) {
			pool.running[installID]++
			leave()
			pool.mu.Unlock()
			return nil
		}
		if ticket == 0 {
			pool.nextID++
			ticket = pool.nextID
			pool.waiting[installID] = append(waiting, ticket)
		}
		pool.mu.Unlock()
		if patience.over() {
			pool.mu.Lock()
			leave()
			pool.mu.Unlock()
			return errAppWorkerBusy
		}
		select {
		case <-ctx.Done():
			pool.mu.Lock()
			leave()
			pool.mu.Unlock()
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// place takes one of the server's places for a call, waiting for one to come
// free.
func (pool *appWorkerPool) place(ctx context.Context, installID string) error {
	count := func(change int) {
		pool.mu.Lock()
		defer pool.mu.Unlock()
		countApp(pool.placing, installID, change)
	}
	count(1)
	defer count(-1)
	select {
	case pool.placesAtOnce() <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// working says whether any of an app's calls has a worker now, or waits for one.
func (pool *appWorkerPool) working(installID string) bool {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	return pool.running[installID] > 0 || len(pool.waiting[installID]) > 0
}

func (pool *appWorkerPool) unreserve(installID string) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	pool.running[installID]--
}

// take gives a reserved call a worker: an idle one, or one started for it.
func (pool *appWorkerPool) take(installID string) (*appWorkerConn, error) {
	pool.mu.Lock()
	if idle := pool.idle[installID]; len(idle) > 0 {
		conn := idle[len(idle)-1]
		pool.idle[installID] = idle[:len(idle)-1]
		pool.markBusy(installID, conn)
		pool.mu.Unlock()
		return conn, nil
	}
	countApp(pool.starting, installID, 1)
	pool.mu.Unlock()
	conn, err := appWorkerStart()
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if err != nil {
		pool.running[installID]--
		countApp(pool.starting, installID, -1)
		return nil, err
	}
	conn.starting = true
	pool.markBusy(installID, conn)
	return conn, nil
}

func (pool *appWorkerPool) markBusy(installID string, conn *appWorkerConn) {
	if pool.busy[installID] == nil {
		pool.busy[installID] = map[*appWorkerConn]bool{}
	}
	pool.busy[installID][conn] = true
}

func (pool *appWorkerPool) give(installID string, conn *appWorkerConn) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	pool.running[installID]--
	delete(pool.busy[installID], conn)
	if len(pool.busy[installID]) == 0 {
		delete(pool.busy, installID)
	}
	conn.tenancy, conn.end = "", nil
	if conn.child.Stopped() || conn.halted != nil {
		go conn.stop()
		return
	}
	conn.used = time.Now()
	pool.idle[installID] = append(pool.idle[installID], conn)
}

// exchange runs the call on the worker with the platform's bounds, its host
// calls answered by host; the engine ends a worker whose answer is late or
// garbled.
func (pool *appWorkerPool) exchange(conn *appWorkerConn, call appWorkerCall, host appWorkerAnswers) ([]byte, error) {
	timeout := call.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	pages := call.MemoryPages
	if pages == 0 {
		pages = appWorkerLimits.memoryPages
	}
	maxOutput := call.MaxOutput
	if maxOutput == 0 {
		maxOutput = appWorkerMaxOutput
	}
	ctx, end := context.WithCancel(context.Background())
	defer end()
	pool.mu.Lock()
	if conn.end = end; conn.halted != nil {
		end()
	}
	pool.mu.Unlock()
	// The run counts its host calls itself (appWorkerHost.answer).
	return conn.child.Run(ctx, appengine.Call{Wasm: call.Wasm, Function: call.Function, Input: call.Input,
		Hosts: appWorkerHosts(host), MaxHostCalls: -1, Timeout: timeout, Long: call.Long, Resident: call.Resident,
		MemoryPages: pages, MaxOutput: maxOutput, CompiledIn: call.CompiledIn})
}

// endIdle ends workers idle for five minutes, and all of an app's workers
// when it stops.
func (pool *appWorkerPool) endIdle(now time.Time, stopped func(string) bool) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	for installID, idle := range pool.idle {
		kept := idle[:0]
		for _, conn := range idle {
			if now.Sub(conn.used) > appWorkerIdle || stopped(installID) {
				go conn.stop()
				continue
			}
			kept = append(kept, conn)
		}
		pool.idle[installID] = kept
	}
}
