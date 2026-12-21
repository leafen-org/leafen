// Package apart does work on what someone sent — reading a file's words,
// making a published file's copy, adding a row to a workbook — in a process
// of its own: this same program, started again with the work's variable set,
// which takes its input, gives its answer and ends before anything else of
// the program starts. A process can be given a memory bound and a stack
// bound, and ended when its time is up, which code in the server can't: a
// file can make the code that unpacks it recurse past any stack, ask for
// more memory than there is, or loop, and none of that is caught where it
// happens. Done apart, such a file's work fails alone; the server, the other
// files and everyone else go on. Where the platform starts no processes (a
// phone), or this one can't be started, the work is done where it is asked,
// bounded there by the budgets of the package that does it.
//
// It keeps to the standard library, as the packages that use it do.
package apart

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/childstart"
)

// Work is one kind of work done apart, the same on both sides: the variable
// the program is started again with, and its value, which changes whenever
// what the work is handed or answers does; the most memory it may hold, past
// which it ends, on a server that plans for planFull or more (Plan); and how
// long it has, from its start to its answer read.
type Work struct {
	Variable, Version string
	Memory            int64
	Time              time.Duration
}

var (
	// ErrBounds is the end of a work that went past its memory or its time.
	ErrBounds = errors.New("apart: the work went past its memory or its time")
	// ErrStopped is the end of a work that stopped before it answered, any
	// other way: what it was handed broke it.
	ErrStopped = errors.New("apart: the work stopped")
)

// What the works' processes hold is a share of the memory the server plans
// for, as what the rest of the server holds is: a process's memory is the
// server's container's too, and a work that held 512 MiB in a server planned
// for 512 MiB took it past its critical mark, every request waiting, before
// the system ended the work. On a server that plans for planFull or more
// each work holds what it says and as many run at once as are asked for;
// on one that plans for less each holds at most a quarter of the plan
// (never under memoryLeast) and those under way together at most two
// fifths of it, the next waiting for room rather than being refused — one
// always runs. A reader keeps no more of a file than the words it gives
// (filetext's budget), so a quarter reads what a whole server read.
var planned atomic.Int64

// Plan sets the memory the server plans for, in bytes (the server's own
// account.Checks.Memory); 0, not known, keeps every work as it says.
func Plan(bytes int64) { planned.Store(bytes) }

const (
	// planFull is the memory planned for from which each work holds what it
	// says.
	planFull = 2 << 30
	// memoryLeast is the least a work holds, whatever the plan.
	memoryLeast = 64 << 20
	// memoryVariable hands the process the memory it may hold.
	memoryVariable = "LEAFEN_APART_MEMORY"
)

// memory is the most the work's process may hold on this server.
func (work Work) memory() int64 {
	plan := planned.Load()
	if plan <= 0 || plan >= planFull {
		return work.Memory
	}
	return min(work.Memory, max(memoryLeast, plan/4))
}

// room is what the works under way hold together.
var room struct {
	sync.Mutex
	held  int64
	freed chan struct{}
}

// holdRoom holds a work's memory beside those under way, waiting until it fits
// in two fifths of the plan; give it back with the func it answers.
func holdRoom(ctx context.Context, memory int64) (func(), error) {
	for {
		plan := planned.Load()
		room.Lock()
		if room.held == 0 || plan <= 0 || plan >= planFull || room.held+memory <= plan*2/5 {
			room.held += memory
			room.Unlock()
			return func() {
				room.Lock()
				room.held -= memory
				if room.freed != nil {
					close(room.freed)
					room.freed = nil
				}
				room.Unlock()
			}, nil
		}
		if room.freed == nil {
			room.freed = make(chan struct{})
		}
		freed := room.freed
		room.Unlock()
		select {
		case <-freed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

const (
	// stackMost is the most stack a work's goroutine may have: past it the
	// process ends, as the server's would at the runtime's own bound of a
	// gigabyte.
	stackMost = 64 << 20
	// memoryExit is how a work past its memory ends itself.
	memoryExit = 3
	// stoppedExit is how a work whose do failed ends.
	stoppedExit = 2
)

// Runs says whether work is done apart here.
func Runs() bool {
	if runtime.GOOS == "ios" || runtime.GOOS == "android" {
		return false
	}
	_, err := os.Executable()
	return err == nil
}

// Serve, called from the init of the package that does the work, does it
// and ends the program, where the program was started to do it: do reads
// what the work is handed and writes its answer. An error from do ends the
// process as stopped.
func (work Work) Serve(do func(input io.Reader, output io.Writer) error) {
	if os.Getenv(work.Variable) != work.Version {
		return
	}
	os.Exit(work.serve(do))
}

func (work Work) serve(do func(input io.Reader, output io.Writer) error) int {
	runtime.GOMAXPROCS(2)
	// The server says how much it may hold, never more than the work says.
	memory := work.Memory
	if given, err := strconv.ParseInt(os.Getenv(memoryVariable), 10, 64); err == nil && given > 0 {
		memory = min(memory, given)
	}
	debug.SetMemoryLimit(memory / 2)
	debug.SetMaxStack(stackMost)
	// Where the system ends processes when memory runs out, this one goes
	// first (Linux; elsewhere the file isn't there).
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
	go watchMemory(memory)
	output := bufio.NewWriterSize(os.Stdout, 64<<10)
	if err := do(bufio.NewReaderSize(os.Stdin, 64<<10), output); err != nil {
		return stoppedExit
	}
	if err := output.Flush(); err != nil {
		return stoppedExit
	}
	return 0
}

// watchMemory ends the process once the memory it holds passes most.
func watchMemory(most int64) {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	for range time.Tick(10 * time.Millisecond) {
		metrics.Read(samples)
		if samples[0].Value.Kind() != metrics.KindUint64 || samples[1].Value.Kind() != metrics.KindUint64 {
			return
		}
		if samples[0].Value.Uint64()-samples[1].Value.Uint64() > uint64(most) {
			os.Exit(memoryExit)
		}
	}
}

// Run does the work apart: give writes what it is handed and take reads its
// answer, each in the work's own form, take all of it. ran is false where no
// process could be started here, for the work to be done where it was
// asked. A work that ends past its memory or its time is ErrBounds, one that
// ends otherwise before its answer is read ErrStopped; an error of give's or
// take's is the work's otherwise.
func (work Work) Run(ctx context.Context, give func(input io.Writer) error, take func(output io.Reader) error) (ran bool, err error) {
	if !Runs() {
		return false, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return false, nil
	}
	memory := work.memory()
	release, err := holdRoom(ctx, memory)
	if err != nil {
		return true, err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, work.Time)
	defer cancel()
	command := exec.Command(executable)
	command.Env = []string{work.Variable + "=" + work.Version, memoryVariable + "=" + strconv.FormatInt(memory, 10)}
	command.Stderr = io.Discard
	withoutWindow(command)
	input, output, err := childstart.Start(command)
	if err != nil {
		return false, nil
	}
	defer output.Close()
	// Its time up, or the work given up, the process ends, and with it its output.
	defer context.AfterFunc(ctx, func() { _ = command.Process.Kill() })()
	// A failure handing the work over — or a defect in it — ends the process,
	// and the work fails with it.
	var fed atomic.Value
	go func() {
		defer input.Close()
		defer func() {
			if recovered := recover(); recovered != nil {
				fed.Store(fmt.Errorf("apart: what the work is given broke on the way: %v", recovered))
				_ = command.Process.Kill()
			}
		}()
		if err := give(input); err != nil {
			fed.Store(err)
			_ = command.Process.Kill()
		}
	}()
	taken := take(output)
	if taken == nil {
		// An answer is all there is: more after it is a work gone wrong.
		var more [1]byte
		if count, _ := io.ReadFull(output, more[:]); count > 0 {
			taken = fmt.Errorf("%w: it answered more than its answer", ErrStopped)
		}
	}
	if taken != nil {
		_ = command.Process.Kill()
	}
	waited := command.Wait()
	given, _ := fed.Load().(error)
	if waited == nil && taken == nil && given == nil {
		return true, nil
	}
	// A process that ended by itself exits with a code of its own; one ended
	// by a signal (no code, -1) was ended here, or by the system, which ends
	// first what holds the most memory when there is none left.
	var exit *exec.ExitError
	exited := errors.As(waited, &exit)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return true, fmt.Errorf("%w: it ran past its time", ErrBounds)
	case ctx.Err() != nil:
		return true, ctx.Err()
	case exited && exit.ExitCode() == memoryExit:
		return true, fmt.Errorf("%w: it held more than its memory", ErrBounds)
	case exited && exit.ExitCode() >= stoppedExit:
		return true, fmt.Errorf("%w: %w", ErrStopped, waited)
	case given != nil:
		return true, given
	case exited && exit.ExitCode() < 0 && (errors.Is(taken, io.EOF) || errors.Is(taken, io.ErrUnexpectedEOF)):
		return true, fmt.Errorf("%w: the system ended it", ErrBounds)
	case taken != nil:
		return true, taken
	}
	return true, fmt.Errorf("%w: %w", ErrStopped, waited)
}
