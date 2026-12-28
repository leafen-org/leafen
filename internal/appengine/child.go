package appengine

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"time"

	extism "github.com/extism/go-sdk"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/sys"
)

const (
	// cachedModules is how many compiled modules a child keeps.
	cachedModules = 8
	// keptInstances is how many instances a child keeps for their next calls.
	keptInstances = 4
	// compileLimit bounds compiling a module, which isn't the call's time:
	// a large module on a busy machine takes longer than a call may, and an
	// app's first call failed right after it was installed.
	compileLimit = 2 * time.Minute
	// compileCores is how many cores compile a module at most: a call waits
	// for it, and a Go module of 6 MB takes one core of a small NAS seven
	// seconds. An app in demand starts two children at once, which is a small
	// NAS's four, and each core more holds another 20 MB for as long as the
	// child rests.
	compileCores = 2
	// longestCall is the most a call may run.
	longestCall = 60 * time.Second
	// MaxLongCall is the most a long call (Call.Long) may run.
	MaxLongCall = time.Hour
)

var errModuleMissing = errors.New("module not loaded")

// childLoop is the child's side: its pipes, the modules it compiled, the
// instances it keeps, and the call and host call it is on.
type childLoop struct {
	in      *bufio.Reader
	out     *bufio.Writer
	modules map[string]*extism.CompiledPlugin
	// kept is the compiled-code store a module was compiled with, closed
	// with it: the store holds the module's code in memory until then.
	kept   map[string]wazero.CompilationCache
	order  []string
	hostID int64
	callID int64
	// calling ends with the call it is on: a module that rests wakes for it (rest).
	calling context.Context
	// began is when that call did.
	began time.Time
	// longer has the call it is on last longer (longer.go).
	longer func(lasts time.Duration)
	// blocks is the memory of the call it is on (blocks.go).
	blocks runBlocks
	// pace watches what its calls take of a core, where a child starts at the server's priority (pace.go).
	pace *pace
	// ahead is how far ahead of the wall's the modules' clock is.
	ahead time.Duration
	// prints is where they print (printed.go).
	prints printer
	// process says the child is a process of its own, which the parent can end as a module runs (overran.go).
	process bool
	// Instances kept for their next calls, by resident name, the oldest first.
	resident      map[string]keptInstance
	residentOrder []string
}

// keptInstance is an instance kept between calls, with the compiled module
// it was made from.
type keptInstance struct {
	key    string
	plugin *extism.Plugin
}

// RunChild is the whole of the engine's child process: it narrows itself,
// then serves calls until its input closes. It runs below the server's
// priority or, where a call would come late there, at the server's own as
// long as the call takes little of a core (pace.go). The program's entry runs
// it for the argument the parent starts the child with (Config.Command).
func RunChild(stdin io.Reader, stdout io.Writer) int {
	watched := callPace()
	if watched == nil {
		runBelow()
	} else {
		// The watch runs beside the module, which lets no other Go code have its turn as it runs.
		runtime.GOMAXPROCS(max(2, runtime.GOMAXPROCS(0)))
	}
	os.Clearenv()
	limitProcess()
	// A call's memory may be up to 256 MB; the rest is the child's own.
	debug.SetMemoryLimit(320 << 20)
	return (&childLoop{pace: watched, process: true}).serve(stdin, stdout)
}

// Serve serves calls until its input closes: RunChild's work, which a
// server that starts no process for it runs itself over pipes (NewChild),
// in wazero's sandbox without a process's limits.
func Serve(stdin io.Reader, stdout io.Writer) int { return serve(stdin, stdout, nil) }

func serve(stdin io.Reader, stdout io.Writer, watched *pace) int {
	return (&childLoop{pace: watched}).serve(stdin, stdout)
}

func (worker *childLoop) serve(stdin io.Reader, stdout io.Writer) int {
	worker.in, worker.out, worker.modules = bufio.NewReader(stdin), bufio.NewWriter(stdout), map[string]*extism.CompiledPlugin{}
	worker.kept, worker.resident = map[string]wazero.CompilationCache{}, map[string]keptInstance{}
	worker.prints.worker = worker
	for {
		frame, err := readFrame(worker.in)
		if errors.Is(err, io.EOF) {
			return 0
		}
		if err != nil {
			return 2
		}
		if frame.Op != "call" {
			continue
		}
		worker.prints.listens(frame)
		output, callErr := worker.call(frame)
		worker.prints.passes(len(worker.prints.line))
		reply := message{Op: "result", ID: frame.ID, Result: output, Last: worker.pace.isBelow()}
		if callErr != nil {
			reply.Error = callErr.Error()
			reply.Missing = errors.Is(callErr, errModuleMissing)
			reply.Refusal = errors.As(callErr, new(Refusal))
			reply.PastLimit = errors.As(callErr, new(PastLimit))
		}
		if err := writeFrame(worker.out, reply); err != nil || worker.out.Flush() != nil {
			return 2
		}
	}
}

func (worker *childLoop) call(frame message) ([]byte, error) {
	worker.callID, worker.ahead = frame.ID, time.Duration(frame.AheadMs)*time.Millisecond
	pages := frame.MemoryPages
	if pages == 0 || pages > 4096 {
		pages = 1024
	}
	timeout, longest := time.Duration(frame.TimeoutMs)*time.Millisecond, longestCall
	if frame.Long {
		longest = MaxLongCall
	}
	if timeout <= 0 || timeout > longest {
		timeout = 10 * time.Second
	}
	key, looks := moduleKey(frame), frame.Checked || !worker.process
	compiled, ok := worker.modules[key]
	if !ok {
		if len(frame.Wasm) == 0 {
			return nil, errModuleMissing
		}
		compiling, done := context.WithTimeout(experimental.WithCompilationWorkers(context.Background(), min(compileCores, runtime.GOMAXPROCS(0))), compileLimit)
		defer done()
		config := wazero.NewRuntimeConfig().WithCloseOnContextDone(looks).WithMemoryLimitPages(pages)
		hosts := frame.Hosts
		if frame.Unknown {
			hosts = append(slices.Clone(hosts), importedHosts(frame.Wasm)...)
		}
		compile := func(config wazero.RuntimeConfig) (*extism.CompiledPlugin, error) {
			return extism.NewCompiledPlugin(compiling, extism.Manifest{
				Wasm: []extism.Wasm{extism.WasmData{Data: frame.Wasm}},
				// No outside requests: Extism's own HTTP is refused (no hosts
				// allowed, no response bytes), and no paths are mounted.
				Memory: &extism.ManifestMemory{MaxPages: pages, MaxHttpResponseBytes: 0, MaxVarBytes: 1 << 20},
			}, extism.PluginConfig{
				EnableWasi:    true,
				RuntimeConfig: config,
			}, worker.hostFunctions(hosts))
		}
		// Code compiled before, by this child or an earlier one, is read
		// back; a folder that can't be used only means compiling again, and so
		// does one gone meanwhile: a version of the app installed as this one
		// compiled takes its folder (machinecode).
		var kept wazero.CompilationCache
		if frame.CompiledIn != "" {
			if store, err := wazero.NewCompilationCacheWithDir(frame.CompiledIn); err == nil {
				kept = store
			}
		}
		var err error
		if kept != nil {
			if compiled, err = compile(config.WithCompilationCache(kept)); err != nil {
				_ = kept.Close(context.Background())
				kept = nil
			}
		}
		if kept == nil && (err == nil || ofFiles(err)) {
			compiled, err = compile(config)
		}
		if err != nil {
			return nil, fmt.Errorf("the module doesn't load: %w", err)
		}
		// What only compiling held goes back to the system: the child rests
		// with the module far longer than it compiled it.
		debug.FreeOSMemory()
		worker.modules[key] = compiled
		if kept != nil {
			worker.kept[key] = kept
		}
		worker.order = append(worker.order, key)
		if len(worker.order) > cachedModules {
			oldest := worker.order[0]
			worker.order = worker.order[1:]
			_ = worker.modules[oldest].Close(context.Background())
			delete(worker.modules, oldest)
			if store, ok := worker.kept[oldest]; ok {
				_ = store.Close(context.Background())
				delete(worker.kept, oldest)
			}
		}
	}
	if frame.Load {
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	began, over := time.Now(), time.AfterFunc(timeout, cancel)
	defer over.Stop()
	worker.calling, worker.began, worker.blocks = ctx, began, runBlocks{}
	worker.longer = func(lasts time.Duration) {
		if lasts = min(lasts, longest); lasts > timeout && over.Stop() {
			timeout = lasts
			over.Reset(time.Until(began.Add(timeout)))
		}
	}
	plugin, kept, err := worker.instance(ctx, compiled, key, frame.Resident)
	if err != nil {
		return nil, fmt.Errorf("the module doesn't start: %w", err)
	}
	if !looks {
		if err := worker.say(message{Op: "begun", ID: frame.ID}); err != nil {
			return nil, err
		}
	}
	watched := worker.pace.watch()
	status, output, err := plugin.CallWithContext(ctx, frame.Function, frame.Input)
	watched()
	// An error the module set itself is its reason; a trap, an exit or the
	// time passing is the call's failure.
	if err != nil && ctx.Err() == nil {
		if reason := plugin.GetErrorWithContext(ctx); reason != "" && reason == err.Error() {
			err = Refusal{Reason: reason}
		}
	}
	// A kept instance goes on only after a call that ended well.
	if !kept || err != nil || status != 0 || ctx.Err() != nil {
		worker.forget(frame.Resident, plugin, kept)
	}
	if ctx.Err() != nil {
		return nil, PastLimit{Text: fmt.Sprintf("the call ran past %s", timeout)}
	}
	if err != nil {
		return nil, err
	}
	if status != 0 {
		return nil, fmt.Errorf("the call ended with %d", status)
	}
	if frame.MaxOutput > 0 && len(output) > frame.MaxOutput {
		return nil, fmt.Errorf("the output is larger than %d bytes", frame.MaxOutput)
	}
	return output, nil
}

// say writes the parent a frame.
func (worker *childLoop) say(frame message) error {
	if err := writeFrame(worker.out, frame); err != nil {
		return err
	}
	return worker.out.Flush()
}

// hostFunctions pass each host call to the parent and wait for its answer.
// The parent's refusal reaches the module as {"error": "…"}; one that ends
// the run, and a child that can't read, ask or write any more, end it.
func (worker *childLoop) hostFunctions(names []string) []extism.HostFunction {
	functions := []extism.HostFunction{}
	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		functions = append(functions, extism.NewHostFunctionWithStack(name,
			func(_ context.Context, plugin *extism.CurrentPlugin, stack []uint64) {
				payload, err := worker.blocks.payload(plugin, stack[0])
				if err != nil {
					panic(err)
				}
				answer, refusal, err := worker.askParent(name, payload)
				if err != nil {
					panic(err)
				}
				if refusal != "" {
					answer, _ = json.Marshal(map[string]string{"error": refusal})
				}
				worker.blocks.called(plugin)
				offset, err := plugin.WriteBytes(answer)
				if err != nil {
					panic(err)
				}
				stack[0] = offset
			}, []extism.ValueType{extism.ValueTypePTR}, []extism.ValueType{extism.ValueTypePTR}))
	}
	return functions
}

// askParent is the parent's answer to a host call, or its refusal.
func (worker *childLoop) askParent(name string, payload []byte) ([]byte, string, error) {
	worker.hostID++
	if err := worker.say(message{Op: "host", ID: worker.callID, HostID: worker.hostID, Name: name, Payload: payload,
		RanMs: time.Since(worker.began).Milliseconds()}); err != nil {
		return nil, "", err
	}
	reply, err := readFrame(worker.in)
	for ; err == nil && reply.Op == "longer" && reply.ID == worker.callID; reply, err = readFrame(worker.in) {
		worker.longer(time.Duration(reply.TimeoutMs) * time.Millisecond)
	}
	if err != nil {
		return nil, "", err
	}
	if reply.Op != "host_reply" || reply.HostID != worker.hostID {
		return nil, "", errors.New("the parent answered out of turn")
	}
	worker.ahead = time.Duration(reply.AheadMs) * time.Millisecond
	switch {
	case reply.Error != "" && reply.End:
		return nil, "", errors.New(reply.Error)
	case reply.Error != "":
		return nil, reply.Error, nil
	}
	return reply.Result, "", nil
}

// instance is the call's instance: the one kept under its resident name for
// this compiled module, or a new one — kept when the call names one.
func (worker *childLoop) instance(ctx context.Context, compiled *extism.CompiledPlugin, key, resident string) (*extism.Plugin, bool, error) {
	if kept, ok := worker.resident[resident]; ok && resident != "" {
		if kept.key == key {
			return kept.plugin, true, nil
		}
		worker.forget(resident, kept.plugin, true)
	}
	// The clocks and random numbers WASI gives a module are the real ones:
	// wazero's defaults are a fixed date and a fixed sequence, which would
	// date every run alike and repeat the ids modules make. The day alone may
	// be put ahead (Config.Ahead).
	plugin, err := compiled.Instance(ctx, extism.PluginInstanceConfig{ModuleConfig: wazero.NewModuleConfig().WithStdout(&worker.prints).WithStderr(&worker.prints).
		WithWalltime(worker.walltime, sys.ClockResolution(time.Microsecond.Nanoseconds())).WithSysNanotime().WithNanosleep(worker.rest).WithRandSource(rand.Reader)})
	if err != nil || resident == "" {
		return plugin, false, err
	}
	worker.resident[resident] = keptInstance{key: key, plugin: plugin}
	worker.residentOrder = append(worker.residentOrder, resident)
	if len(worker.residentOrder) > keptInstances {
		oldest := worker.residentOrder[0]
		worker.forget(oldest, worker.resident[oldest].plugin, true)
	}
	return plugin, true, nil
}

// walltime is the day and the time a module reads.
func (worker *childLoop) walltime() (seconds int64, nanoseconds int32) {
	now := time.Now().Add(worker.ahead)
	return now.Unix(), int32(now.Nanosecond())
}

// rest is a module's sleep, as long as it asks and no longer than its call's
// time: one that slept past it held its child, and whoever waited for it,
// until the parent ended the child.
func (worker *childLoop) rest(nanoseconds int64) {
	woken := time.NewTimer(time.Duration(nanoseconds))
	defer woken.Stop()
	select {
	case <-woken.C:
	case <-worker.calling.Done():
	}
}

// forget closes an instance, and stops keeping it if it was kept.
func (worker *childLoop) forget(name string, plugin *extism.Plugin, kept bool) {
	if plugin != nil {
		_ = plugin.Close(context.Background())
	}
	if !kept {
		return
	}
	delete(worker.resident, name)
	worker.residentOrder = slices.DeleteFunc(worker.residentOrder, func(each string) bool { return each == name })
}
