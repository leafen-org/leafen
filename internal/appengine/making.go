package appengine

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

// A module compiles in seconds of a small server's core, and a screen that
// opens asks several things at once: each call of an app just installed
// started a child that compiled the same module beside the others, all of them
// the slower for it. So one child compiles it, and the calls that come
// meanwhile wait for the machine code it keeps (Call.CompiledIn), holding no
// place; and a module just installed is taken in before anyone calls it (Warm).
//
// A mark beside the code says that it is there, so that a module whose code is
// kept is neither waited for nor taken in again: each child reads it by itself.

// making are the modules children compile now, by their marks, over every
// engine: each closes as its code is there, or won't be.
var making = struct {
	sync.Mutex
	under map[string]chan struct{}
}{under: map[string]chan struct{}{}}

// madeBy is what the code is good for: the runtime that made it, as the
// runtime itself tells its own, and the processor.
var madeBy = sync.OnceValue(func() string {
	version := "dev"
	if build, read := debug.ReadBuildInfo(); read {
		for _, module := range build.Deps {
			if module.Path == "github.com/tetratelabs/wazero" {
				version = module.Version
			}
		}
	}
	return strings.Map(func(each rune) rune {
		if each >= 'a' && each <= 'z' || each >= 'A' && each <= 'Z' || each >= '0' && each <= '9' || each == '.' || each == '-' {
			return each
		}
		return '_'
	}, version+"-"+runtime.GOARCH)
})

// madeMark is the mark of what a call's module compiles to, "" where no code
// is kept for another child to read. The memory bound and the host functions a
// call names change nothing of the code.
func madeMark(call Call) string {
	if call.CompiledIn == "" {
		return ""
	}
	name := "made-" + madeBy()
	if callFrame(call).Checked {
		name += "-checked"
	}
	return filepath.Join(call.CompiledIn, name)
}

// Kept says that a call's module needn't be compiled: its machine code is kept
// for the next child.
func Kept(call Call) bool {
	mark := madeMark(call)
	if mark == "" {
		return false
	}
	_, err := os.Stat(mark)
	return err == nil
}

// makes says that a child compiles a call's module from now on, until made is
// told whether it did; or answers what closes as the one that does already is
// done with it.
func makes(call Call) (made func(did bool), others <-chan struct{}) {
	mark := madeMark(call)
	if mark == "" || Kept(call) {
		return func(bool) {}, nil
	}
	making.Lock()
	defer making.Unlock()
	if others, under := making.under[mark]; under {
		return nil, others
	}
	done, once := make(chan struct{}), sync.Once{}
	making.under[mark] = done
	return func(did bool) {
		once.Do(func() {
			if did {
				// dropped write: without its mark the code is only looked for again
				_ = os.WriteFile(mark, nil, 0o600)
			}
			making.Lock()
			defer making.Unlock()
			delete(making.under, mark)
			close(done)
		})
	}, nil
}

// awaits waits for the code another child compiles, as long as the call has.
func awaits(ctx context.Context, others <-chan struct{}, until time.Time) error {
	over := (<-chan time.Time)(nil)
	if !until.IsZero() {
		timer := time.NewTimer(time.Until(until))
		defer timer.Stop()
		over = timer.C
	}
	select {
	case <-others:
		return nil
	case <-over:
		return ErrBusy
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Warm has a child take a call's module in and run nothing, so that the calls
// after it find its machine code: that of an app just installed. It waits for
// a place as any call does, and ends, its child with it, as ctx does.
func (engine *Engine) Warm(ctx context.Context, call Call) error {
	call.load, call.Long, call.Unhurried = true, true, true
	_, err := engine.Run(ctx, call)
	return err
}
