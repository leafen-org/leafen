package hostedjs

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"

	"leafen.org/leafen/internal/appengine"
)

// Reading a module of a hundred kilobytes takes QuickJS far longer than
// running what most of them do, so each job's modules are read once, in an
// instance where nothing of them runs, and kept as bytecode for the runs
// after. QuickJS trusts bytecode, so what is kept is only what the engine
// made itself, in this server's memory: none is written down or taken in.
// It is kept for the code it was made of, by a digest the runner takes of
// the code as it was read: no caller names one, so none can have its code
// kept as another's.

// keptBytecode is how much bytecode a runner keeps, the jobs' run last.
const keptBytecode = 64 << 20

// compiled keeps jobs' modules as bytecode, by the digest of their names and code.
type compiled struct {
	mu    sync.Mutex
	jobs  map[string]*list.Element
	order list.List
	size  int
}

type compiledJob struct {
	key     string
	modules [][]byte
	size    int
}

func (kept *compiled) get(key string) ([][]byte, bool) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	element, held := kept.jobs[key]
	if !held {
		return nil, false
	}
	kept.order.MoveToFront(element)
	return element.Value.(compiledJob).modules, true
}

func (kept *compiled) put(key string, modules [][]byte) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if kept.jobs == nil {
		kept.jobs = map[string]*list.Element{}
	}
	if _, held := kept.jobs[key]; held {
		return
	}
	job := compiledJob{key: key, modules: modules}
	for _, module := range modules {
		job.size += len(module)
	}
	kept.jobs[key] = kept.order.PushFront(job)
	kept.size += job.size
	for kept.size > keptBytecode && kept.order.Len() > 1 {
		oldest := kept.order.Remove(kept.order.Back()).(compiledJob)
		delete(kept.jobs, oldest.key)
		kept.size -= oldest.size
	}
}

// bytecode is a job's modules as the engine runs them, its own before them.
func (runner *Runner) bytecode(ctx context.Context, modules []Module) ([][]byte, error) {
	names := map[string]bool{}
	parts, size := [][]byte{[]byte(own + "url"), urlModule, []byte(own + "console"), consoleModule, []byte(own + "web"), webModule}, 0
	for _, module := range modules {
		switch {
		case module.Name == "" || strings.HasPrefix(module.Name, own) || strings.ContainsRune(module.Name, 0):
			return nil, fmt.Errorf("a module can't be named %q", module.Name)
		case names[module.Name]:
			return nil, fmt.Errorf("two modules are named %q", module.Name)
		}
		names[module.Name] = true
		code, err := module.Code()
		if err != nil {
			return nil, fmt.Errorf("the module %q wasn't read: %w", module.Name, err)
		}
		if size += len(code); size > MaxCode {
			return nil, fmt.Errorf("the code is larger than %d MB", MaxCode>>20)
		}
		parts = append(parts, []byte(module.Name), code)
	}
	input := pack(parts...)
	// Every name and code after its length, so no two jobs read the same.
	sum := sha256.Sum256(input)
	key := hex.EncodeToString(sum[:])
	if kept, held := runner.compiled.get(key); held {
		return kept, nil
	}
	output, err := runner.engine.Run(ctx, appengine.Call{Module: engineDigest(), Open: openEngine, Function: "compile", Input: input,
		Hosts: map[string]appengine.HostFunc{"hosted": func(context.Context, []byte) ([]byte, error) {
			return nil, appengine.EndRun(errors.New("reading code asks for nothing"))
		}},
		Timeout: compileLimit, MemoryPages: memoryPages, MaxOutput: maxBytecode})
	if err != nil {
		return nil, reason(err)
	}
	read, err := unpack(output)
	if err != nil || len(read)*2 != len(parts) {
		return nil, errors.New("the engine's bytecode doesn't read")
	}
	// Each after its name, as the engine finds it by.
	made := make([][]byte, 0, len(parts))
	for index, bytes := range read {
		made = append(made, parts[index*2], bytes)
	}
	runner.compiled.put(key, made)
	return made, nil
}

var engineDigest = sync.OnceValue(func() string {
	sum := sha256.Sum256(engine)
	return "hostedjs:" + hex.EncodeToString(sum[:])
})

func openEngine() ([]byte, error) { return engine, nil }

// pack writes parts as the engine reads them: each after its length in four
// bytes, little-endian; unpack reads them back.
func pack(parts ...[]byte) []byte {
	size := 0
	for _, part := range parts {
		size += 4 + len(part)
	}
	packed := make([]byte, 0, size)
	for _, part := range parts {
		packed = append(binary.LittleEndian.AppendUint32(packed, uint32(len(part))), part...)
	}
	return packed
}

func unpack(packed []byte) ([][]byte, error) {
	parts := [][]byte{}
	for len(packed) > 0 {
		if len(packed) < 4 || int(binary.LittleEndian.Uint32(packed)) > len(packed)-4 {
			return nil, errors.New("cut short")
		}
		end := 4 + int(binary.LittleEndian.Uint32(packed))
		parts, packed = append(parts, packed[4:end]), packed[end:]
	}
	return parts, nil
}
