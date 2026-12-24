package coderun

import "github.com/tetratelabs/wazero/experimental"

// memory gives a run's module its linear memory, up to a bound: past it the
// module is told there is no more, as by any system, and refused says so, so
// that a run which then ends badly is known to have wanted more. What it
// gives is the system's own, new to each run and given back after it, so
// nothing of a run is left in the child.
type memory struct {
	most    uint64
	refused bool
	given   []*region
}

func (memory *memory) Allocate(_, _ uint64) experimental.LinearMemory {
	made := &region{of: memory}
	memory.given = append(memory.given, made)
	return made
}

func (memory *memory) free() {
	for _, each := range memory.given {
		each.Free()
	}
}

// region is one module's memory: address space for the most it may have, which
// takes the computer's memory only as the module writes in it.
type region struct {
	of   *memory
	held []byte
}

func (region *region) Reallocate(size uint64) []byte {
	if size > region.of.most {
		region.of.refused = true
		return nil
	}
	if region.held == nil {
		held, err := reserve(int(region.of.most))
		if err != nil {
			region.of.refused = true
			return nil
		}
		region.held = held
	}
	return region.held[:size]
}

func (region *region) Free() {
	if region.held != nil {
		release(region.held)
		region.held = nil
	}
}
