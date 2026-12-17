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
// then serves calls until its input closes. The program's entry runs it for
// the argument the parent starts the child with (Config.Command).
func RunChild(stdin io.Reader, stdout io.Writer) int {
	os.Clearenv()
	limitProcess()
	// A call's memory may be up to 256 MB; the rest is the child's own.
	debug.SetMemoryLimit(320 << 20)
	return Serve(stdin, stdout)
}

// Serve serves calls until its input closes: RunChild's work, which a
// server that starts no process for it runs itself over pipes (NewChild),
// in wazero's sandbox without a process's limits.
func Serve(stdin io.Reader, stdout io.Writer) int {
	worker := &childLoop{in: bufio.NewReader(stdin), out: bufio.NewWriter(stdout), modules: map[string]*extism.CompiledPlugin{},
		kept: map[string]wazero.CompilationCache{}, resident: map[string]keptInstance{}}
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
		output, callErr := worker.call(frame)
		reply := message{Op: "result", ID: frame.ID, Result: output}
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
	worker.callID = frame.ID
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
	key := moduleKey(frame)
	compiled, ok := worker.modules[key]
	if !ok {
		if len(frame.Wasm) == 0 {
			return nil, errModuleMissing
		}
		compiling, done := context.WithTimeout(experimental.WithCompilationWorkers(context.Background(), min(compileCores, runtime.GOMAXPROCS(0))), compileLimit)
		defer done()
		config := wazero.NewRuntimeConfig().WithCloseOnContextDone(true).WithMemoryLimitPages(pages)
		// Code compiled before, by this child or an earlier one, is read
		// back; a folder that can't be used only means compiling again.
		var kept wazero.CompilationCache
		if frame.CompiledIn != "" {
			if store, err := wazero.NewCompilationCacheWithDir(frame.CompiledIn); err == nil {
				kept, config = store, config.WithCompilationCache(store)
			}
		}
		var err error
		compiled, err = extism.NewCompiledPlugin(compiling, extism.Manifest{
			Wasm: []extism.Wasm{extism.WasmData{Data: frame.Wasm}},
			// No outside requests: Extism's own HTTP is refused (no hosts
			// allowed, no response bytes), and no paths are mounted.
			Memory: &extism.ManifestMemory{MaxPages: pages, MaxHttpResponseBytes: 0, MaxVarBytes: 1 << 20},
		}, extism.PluginConfig{
			EnableWasi:    true,
			RuntimeConfig: config,
		}, worker.hostFunctions(frame.Hosts))
		if err != nil {
			if kept != nil {
				_ = kept.Close(context.Background())
			}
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
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	plugin, kept, err := worker.instance(ctx, compiled, key, frame.Resident)
	if err != nil {
		return nil, fmt.Errorf("the module doesn't start: %w", err)
	}
	status, output, err := plugin.CallWithContext(ctx, frame.Function, frame.Input)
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

// hostFunctions pass each host call to the parent and wait for its answer.
// The parent's refusal reaches the module as {"error": "…"}; one that ends
// the run, and a child that can't read, ask or write any more, end it.
func (worker *childLoop) hostFunctions(names []string) []extism.HostFunction {
	functions := []extism.HostFunction{}
	for _, name := range slices.Compact(slices.Sorted(slices.Values(names))) {
		functions = append(functions, extism.NewHostFunctionWithStack(name,
			func(_ context.Context, plugin *extism.CurrentPlugin, stack []uint64) {
				payload, err := plugin.ReadBytes(stack[0])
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
	if err := writeFrame(worker.out, message{Op: "host", ID: worker.callID, HostID: worker.hostID, Name: name, Payload: payload}); err != nil {
		return nil, "", err
	}
	if err := worker.out.Flush(); err != nil {
		return nil, "", err
	}
	reply, err := readFrame(worker.in)
	if err != nil {
		return nil, "", err
	}
	if reply.Op != "host_reply" || reply.HostID != worker.hostID {
		return nil, "", errors.New("the parent answered out of turn")
	}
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
	// date every run alike and repeat the ids modules make.
	plugin, err := compiled.Instance(ctx, extism.PluginInstanceConfig{ModuleConfig: wazero.NewModuleConfig().
		WithSysWalltime().WithSysNanotime().WithSysNanosleep().WithRandSource(rand.Reader)})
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
