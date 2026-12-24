package coderun

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

// begins is the function a WASI program begins at.
const begins = "_start"

// orphaned is how long past its bounds a child still at work ends itself: the
// server, which would have ended it, is gone.
const orphaned = 5 * time.Second

// childLoop is the child's side: its pipes, and the modules it compiled.
type childLoop struct {
	in      *bufio.Reader
	out     *bufio.Writer
	modules map[string]*module
}

// module is a compiled module, in a runtime of its own.
type module struct {
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
}

// RunChild is the whole of the child process: it narrows itself, then runs
// what it is asked until its input closes.
func RunChild(stdin io.Reader, stdout io.Writer) int {
	os.Clearenv()
	narrow()
	// Two cores compile a module; one runs it, and the other ends it (orphaned).
	runtime.GOMAXPROCS(2)
	debug.SetMemoryLimit(beside)
	worker := &childLoop{in: bufio.NewReader(stdin), out: bufio.NewWriter(stdout), modules: map[string]*module{}}
	for {
		frame := asked{}
		err := readFrame(worker.in, &frame)
		if errors.Is(err, io.EOF) {
			return 0
		}
		if err != nil {
			return 2
		}
		wasm, err := readAfter(worker.in, frame.Wasm, MaxModule)
		if err != nil {
			return 2
		}
		input, err := readAfter(worker.in, frame.Input, MaxInput)
		if err != nil {
			return 2
		}
		if err := worker.work(frame, wasm, input); err != nil {
			return 2
		}
	}
}

// work runs what it is asked and answers it; its own error is of the pipe.
func (worker *childLoop) work(frame asked, wasm, input []byte) error {
	held, has := worker.modules[frame.Module]
	if !has {
		if err := worker.say(said{ID: frame.ID, Word: wordCompiles}); err != nil {
			return err
		}
		alone := time.AfterFunc(compileMost+orphaned, func() { os.Exit(3) })
		read, err := compile(wasm, frame.CompiledIn)
		alone.Stop()
		if err != nil {
			return worker.say(said{ID: frame.ID, Word: wordRan, Failed: reason(err)})
		}
		held, worker.modules[frame.Module] = read, read
	}
	if err := worker.say(said{ID: frame.ID, Word: wordBegins}); err != nil {
		return err
	}
	alone := time.AfterFunc(time.Duration(frame.TimeMS)*time.Millisecond+orphaned, func() { os.Exit(3) })
	defer alone.Stop()
	began := time.Now()
	output, past, err := held.run(input, frame.MemoryMB, time.Duration(frame.AheadMS)*time.Millisecond)
	ran := said{ID: frame.ID, Word: wordRan, TookMS: time.Since(began).Milliseconds()}
	switch {
	case err != nil && past:
		ran.Memory = true
	case err != nil:
		ran.Failed = reason(err)
	default:
		ran.Output = len(output)
		return worker.say(ran, output)
	}
	return worker.say(ran)
}

func (worker *childLoop) say(word said, after ...[]byte) error {
	if err := writeFrame(worker.out, word, after...); err != nil {
		return err
	}
	return worker.out.Flush()
}

// compile compiles a module, or reads back the code kept in folder. A folder
// that can't be read or written — its disk full, what lies there cut short —
// only means compiling without it.
func compile(wasm []byte, folder string) (*module, error) {
	if folder != "" {
		if kept, err := wazero.NewCompilationCacheWithDir(folder); err == nil {
			if made, err := compileWith(wasm, wazero.NewRuntimeConfig().WithCompilationCache(kept)); err == nil {
				return made, nil
			}
			_ = kept.Close(context.Background())
			_ = os.RemoveAll(folder)
		}
	}
	return compileWith(wasm, wazero.NewRuntimeConfig())
}

func compileWith(wasm []byte, config wazero.RuntimeConfig) (*module, error) {
	ctx := experimental.WithCompilationWorkers(context.Background(), runtime.GOMAXPROCS(0))
	made := &module{runtime: wazero.NewRuntimeWithConfig(ctx, config)}
	// What only compiling held goes back to the system.
	defer debug.FreeOSMemory()
	if err := made.read(ctx, wasm); err != nil {
		_ = made.runtime.Close(ctx)
		return nil, err
	}
	return made, nil
}

// read compiles the module, and says why it isn't one this runs.
func (made *module) read(ctx context.Context, wasm []byte) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("the module doesn't compile: %v", recovered)
		}
	}()
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, made.runtime); err != nil {
		return err
	}
	if made.compiled, err = made.runtime.CompileModule(ctx, wasm); err != nil {
		return fmt.Errorf("the module doesn't load: %w", err)
	}
	for _, each := range made.compiled.ImportedFunctions() {
		if from, name, _ := each.Import(); from != wasi_snapshot_preview1.ModuleName {
			return fmt.Errorf("the module asks for %s.%s: it is given WASI (%s) and nothing else", from, name, wasi_snapshot_preview1.ModuleName)
		}
	}
	if _, is := made.compiled.ExportedFunctions()[begins]; !is {
		return fmt.Errorf("the module has no %s: it is to be a WASI program, which reads its input, writes its output and ends", begins)
	}
	return nil
}

// errOutput ends a run that writes more than it may.
var errOutput = fmt.Errorf("it wrote more than %d MB", MaxOutput>>20)

// output is a run's standard output.
type output struct{ bytes.Buffer }

func (output *output) Write(piece []byte) (int, error) {
	if output.Len()+len(piece) > MaxOutput {
		// An error would be the module's to go on after.
		panic(errOutput)
	}
	return output.Buffer.Write(piece)
}

// run runs the module once, in an instance of its own; past says it wanted
// more memory than it may have.
func (held *module) run(input []byte, memoryMB int, ahead time.Duration) (written []byte, past bool, err error) {
	memory := &memory{most: uint64(memoryMB) << 20}
	defer memory.free()
	defer func() {
		if recovered := recover(); recovered != nil {
			written, past, err = nil, memory.refused, fmt.Errorf("the module doesn't start: %v", recovered)
		}
	}()
	out := &output{}
	// The clocks and random numbers are the real ones, the date as far ahead as
	// the apps' is: wazero's own are a fixed date and a fixed sequence. Its
	// standard error goes nowhere.
	wall := func() (int64, int32) {
		now := time.Now().Add(ahead)
		return now.Unix(), int32(now.Nanosecond())
	}
	module, err := held.runtime.InstantiateModule(experimental.WithMemoryAllocator(context.Background(), memory), held.compiled,
		wazero.NewModuleConfig().WithName("").WithArgs("run").WithStdin(bytes.NewReader(input)).WithStdout(out).
			WithWalltime(wall, sys.ClockResolution(time.Microsecond.Nanoseconds())).WithSysNanotime().WithSysNanosleep().WithRandSource(rand.Reader))
	if module != nil {
		defer module.Close(context.Background())
	}
	if err != nil {
		return nil, memory.refused, err
	}
	return out.Bytes(), false, nil
}

// reason is an error in a few lines, without what the runtime tells its own makers.
func reason(err error) string {
	if errors.Is(err, errOutput) {
		return errOutput.Error()
	}
	text, _, _ := strings.Cut(err.Error(), "Go runtime stack trace:")
	text = strings.TrimPrefix(text, "module[] function["+begins+"] failed: ")
	if most := 2000; len(text) > most {
		text = strings.ToValidUTF8(text[:most], "")
	}
	return strings.TrimSpace(text)
}
