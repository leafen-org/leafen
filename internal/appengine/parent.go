package appengine

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/childstart"
)

// Child is one child as its parent holds it: a process of its own
// (StartChild), or Serve run by the parent itself over pipes (NewChild). It
// runs one call at a time; the caller keeps its calls apart (an Engine's
// slots, or a pool of its own).
type Child struct {
	in      io.WriteCloser
	out     *bufio.Reader
	end     func()
	ended   sync.Once
	stopped atomic.Bool
	// loaded are the modules the child was given, by moduleKey.
	loaded map[string]bool
	nextID int64
	// ahead is how far ahead of the wall's its modules' clock is (Config.Ahead), nil for never.
	ahead func() time.Duration
}

// aheadMs is ahead now, as a frame has it.
func (child *Child) aheadMs() int64 {
	if child.ahead == nil {
		return 0
	}
	return child.ahead().Milliseconds()
}

// StartChild starts command as a child, with an empty environment in an
// empty folder of its own that goes when the child stops.
func StartChild(command *exec.Cmd) (*Child, error) {
	folder, err := os.MkdirTemp("", "leafen-app-engine-*")
	if err != nil {
		return nil, err
	}
	command.Env = []string{}
	command.Dir = folder
	command.Stderr = nil
	in, out, err := childstart.Start(command)
	if err != nil {
		_ = os.RemoveAll(folder)
		return nil, err
	}
	return NewChild(in, out, func() {
		_ = in.Close()
		if command.Process != nil {
			_ = command.Process.Kill()
		}
		_ = command.Wait()
		_ = out.Close()
		_ = os.RemoveAll(folder)
	}), nil
}

// NewChild holds a child the caller runs itself, such as Serve over pipes:
// in is the child's input, out its output, and end ends it.
func NewChild(in io.WriteCloser, out io.Reader, end func()) *Child {
	return &Child{in: in, out: bufio.NewReader(out), end: end, loaded: map[string]bool{}}
}

// Stop ends the child, failing the call it runs; it may be called more than
// once, from any goroutine.
func (child *Child) Stop() {
	child.stopped.Store(true)
	child.ended.Do(child.end)
}

// Stopped says the child was stopped, or stopped itself, and runs no more
// calls.
func (child *Child) Stopped() bool { return child.stopped.Load() }

// Run runs a call on the child, answering its host calls, until its result
// comes. A Refusal is the module's own reason; a PastLimit is a run its time
// ended. The child is stopped when it doesn't answer within the call's time
// and a margin — none but a moment once it said the function begins, as a
// module in a loop ends no other way (overran.go) —, goes away, or answers
// out of turn.
func (child *Child) Run(ctx context.Context, call Call) ([]byte, error) {
	if child.Stopped() {
		return nil, ErrStopped
	}
	child.nextID++
	frame := callFrame(call)
	frame.ID, frame.AheadMs = child.nextID, child.aheadMs()
	key := moduleKey(frame)
	most := call.MaxHostCalls
	if most == 0 {
		most = 200
	}
	timeout := call.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	// Host calls count toward the call's own time; the margin is the
	// child's, and compiling a module it hasn't got has a time of its own.
	started, margin := time.Now(), 5*time.Second
	if !child.loaded[key] {
		margin += compileLimit
	}
	// A long call ends, its child with it, as its caller's ctx ends: a run
	// that asks the host nothing hears of no stop, and would otherwise hold
	// its child for the rest of its hour.
	called := ctx
	if call.Long {
		defer context.AfterFunc(called, child.Stop)()
	}
	// What a host call does ends with the run it is for.
	ctx, end := context.WithCancel(ctx)
	defer end()
	late := time.AfterFunc(timeout+margin, func() { child.Stop(); end() })
	defer late.Stop()
	send := func(withWasm bool) error {
		frame.Wasm = nil
		if withWasm {
			wasm, err := call.module()
			if err != nil {
				return err
			}
			frame.Wasm = wasm
		}
		if err := writeFrame(child.in, frame); errors.Is(err, errFrameTooLarge) {
			return fmt.Errorf("the call's input is %w", err)
		} else if err != nil {
			return child.lost(err)
		}
		return nil
	}
	if err := send(!child.loaded[key]); err != nil {
		return nil, err
	}
	child.loaded[key] = true
	asked, begun, first := 0, false, time.Time{}
	// A host call may have the call last longer (Longer) as it is under way: the child hears of it first.
	until := func(lasts time.Duration) time.Time {
		if lasts > timeout && writeFrame(child.in, message{Op: "longer", ID: frame.ID, TimeoutMs: lasts.Milliseconds()}) == nil {
			timeout = lasts
			late.Reset(time.Until(first.Add(timeout)) + margin)
		}
		return first.Add(timeout)
	}
	for {
		reply, err := readFrame(child.out)
		if err != nil {
			child.Stop()
			if call.Long && called.Err() != nil {
				return nil, called.Err()
			}
			// The child didn't come back in the call's time and its margin.
			if time.Since(started) >= timeout {
				if begun {
					overran.Store(frame.Module, true)
				}
				return nil, PastLimit{Text: fmt.Sprintf("the call ran past %s", timeout)}
			}
			return nil, fmt.Errorf("%w: %w", ErrStopped, err)
		}
		switch {
		case reply.Op == "begun" && reply.ID == frame.ID && !begun:
			begun, started = true, time.Now()
			late.Reset(timeout + overrun)
			if call.up != nil {
				call.up()
			}
		case reply.Op == "printed" && reply.ID == frame.ID && call.Printed != nil:
			call.Printed(reply.Payload)
		case reply.Op == "host" && reply.ID == frame.ID:
			if asked++; asked == 1 {
				// The module runs already, and its time is up a timeout from when it began.
				first = time.Now().Add(-time.Duration(reply.RanMs) * time.Millisecond)
			}
			answer := message{Op: "host_reply", ID: frame.ID, HostID: reply.HostID}
			host, ok := call.Hosts[reply.Name]
			switch {
			case most > 0 && asked > most:
				answer.Error, answer.End = fmt.Sprintf("the run made more than %d host calls", most), true
			case !ok && call.Unknown != nil:
				answer.Result = call.Unknown(ctx, reply.Name)
			case !ok:
				answer.Error = "no such host function"
			default:
				// Its own deadline ends it as the call's time is up, so that it can tell that from a caller who went away.
				within, done := context.WithDeadline(ctx, first.Add(timeout))
				result, hostErr := host(withLonger(within, ctx, until), reply.Payload)
				done()
				if hostErr != nil {
					answer.Error, answer.End = hostErr.Error(), EndsRun(hostErr)
				} else {
					answer.Result = result
				}
			}
			answer.AheadMs = child.aheadMs()
			err := writeFrame(child.in, answer)
			if errors.Is(err, errFrameTooLarge) {
				answer.Result, answer.Error = nil, "the answer is "+err.Error()
				err = writeFrame(child.in, answer)
			}
			if err != nil {
				return nil, child.lost(err)
			}
		case reply.Op == "result" && reply.ID == frame.ID && reply.Missing:
			// The child let the module go (it keeps only a few); send it again.
			late.Reset(timeout + 5*time.Second + compileLimit)
			if err := send(true); err != nil {
				return nil, err
			}
		case reply.Op == "result" && reply.ID == frame.ID:
			if reply.Last {
				child.Stop()
			}
			switch {
			case reply.Error == "":
				return reply.Result, nil
			case reply.Refusal:
				return nil, Refusal{Reason: reply.Error}
			case reply.PastLimit:
				return nil, PastLimit{Text: reply.Error}
			}
			return nil, errors.New(reply.Error)
		default:
			child.Stop()
			return nil, errors.New("the engine's child answered out of turn")
		}
	}
}

// callFrame is the frame a call goes to a child as, without its module.
func callFrame(call Call) message {
	module := call.Module
	if module == "" {
		sum := sha256.Sum256(call.Wasm)
		module = hex.EncodeToString(sum[:])
	}
	frame := message{Op: "call", Module: module, Function: call.Function, Input: call.Input, TimeoutMs: call.Timeout.Milliseconds(),
		MemoryPages: call.MemoryPages, MaxOutput: call.MaxOutput, Long: call.Long, Resident: call.Resident, CompiledIn: call.CompiledIn, Load: call.load}
	if frame.MaxOutput <= 0 {
		frame.MaxOutput = 4 << 20
	}
	frame.Checked = ranOver(module)
	frame.Unknown, frame.Prints = call.Unknown != nil, call.Printed != nil
	// Sorted, so the child knows a module it compiled with the same ones.
	frame.Hosts = slices.Sorted(maps.Keys(call.Hosts))
	return frame
}

// module reads the call's module, for a child that hasn't got it.
func (call Call) module() ([]byte, error) {
	wasm := call.Wasm
	if len(wasm) == 0 && call.Open != nil {
		var err error
		if wasm, err = call.Open(); err != nil {
			return nil, fmt.Errorf("reading the module: %w", err)
		}
	}
	if len(wasm) == 0 || len(wasm) > MaxModuleBytes {
		return nil, fmt.Errorf("the module is %d bytes: one is 1 byte to %d MB", len(wasm), MaxModuleBytes>>20)
	}
	return wasm, nil
}

// lost stops a child its input no longer reaches.
func (child *Child) lost(err error) error {
	child.Stop()
	return fmt.Errorf("%w: %w", ErrStopped, err)
}
