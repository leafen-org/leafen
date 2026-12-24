package appengine

import (
	"bytes"
	"encoding/binary"
	"math"

	extism "github.com/extism/go-sdk"
)

// A run's host calls pass their payloads and answers in blocks of the memory
// Extism's kernel keeps for it, one after another from its start. The kernel
// finds a block by passing every one before it, cuts a freed one to the size
// asked for, and never joins two free neighbours. So a run of thousands of
// calls — a room's loop, an hour of it — leaves tens of thousands of blocks,
// each call slower than the last and the memory fuller, even where the module
// frees all it is done with. The child joins them as the run goes on, and
// reads a payload where its block says it is, without the walk to it.
//
// It reads the kernel's own record of its memory (extism-runtime.wasm, of the
// Extism release go.mod names) for that, and only where every block follows
// from the one before to the very end the record gives: in a memory laid out
// any other way it changes nothing, and asks the kernel.
const (
	// kernelRecord is where the kernel keeps its record; kernelPosition, in
	// it, how many bytes the blocks after it take.
	kernelRecord   = 1
	kernelPosition = kernelRecord + 8
	kernelBlocks   = kernelRecord + 64
	// A block's own record comes before its bytes: its state, its size and
	// how much of that is used, four bytes apart.
	blockRecord = 12
	blockSize   = 4
	blockUsed   = 8
	blockActive = 1
	blockFree   = 2
	// joinEvery is how many host calls a run makes between two joinings: each
	// adds a few blocks at most, so a call passes a few hundred of them. A run
	// that frees nothing has none to join and is looked at less and less, as
	// seldom as joinSeldom.
	joinEvery  = 64
	joinSeldom = 4096
)

// runBlocks is what the child knows of the memory of the run it is on.
type runBlocks struct {
	calls, next int
	// known says the memory was laid out as above when last looked at.
	known bool
}

// payload is a host call's payload, a copy.
func (run *runBlocks) payload(plugin *extism.CurrentPlugin, offset uint64) ([]byte, error) {
	memory := kernelMemory(plugin)
	if run.known && offset >= kernelBlocks+blockRecord && offset <= uint64(len(memory)) {
		block := memory[offset-blockRecord:]
		used := uint64(binary.LittleEndian.Uint32(block[blockUsed:]))
		if block[0] == blockActive && blockRecord+used <= uint64(len(block)) {
			return bytes.Clone(block[blockRecord : blockRecord+used]), nil
		}
	}
	return plugin.ReadBytes(offset)
}

// called counts a host call, and joins the run's free blocks when it is time.
func (run *runBlocks) called(plugin *extism.CurrentPlugin) {
	if run.calls++; run.calls < run.next {
		return
	}
	memory := kernelMemory(plugin)
	run.calls, run.known = 0, laidOut(memory)
	switch {
	case !run.known:
		run.next = math.MaxInt
	case joinFree(memory) > 0 || run.next == 0:
		run.next = joinEvery
	default:
		run.next = min(2*run.next, joinSeldom)
	}
}

// kernelMemory is the memory itself, not a copy: what is written to it the
// kernel reads.
func kernelMemory(plugin *extism.CurrentPlugin) []byte {
	memory := plugin.Memory()
	if memory == nil {
		return nil
	}
	view, _ := memory.Read(0, memory.Size())
	return view
}

// blocksEnd is where the record says the blocks end, 0 where it can't be.
func blocksEnd(memory []byte) uint64 {
	if len(memory) < kernelBlocks {
		return 0
	}
	if position := binary.LittleEndian.Uint64(memory[kernelPosition:]); position <= uint64(len(memory)-kernelBlocks) {
		return kernelBlocks + position
	}
	return 0
}

// laidOut says the memory is blocks from first to last, each active or free,
// that end where the record says.
func laidOut(memory []byte) bool {
	at, end := uint64(kernelBlocks), blocksEnd(memory)
	for at+blockRecord <= end {
		if state := memory[at]; state != blockActive && state != blockFree {
			return false
		}
		at += blockRecord + uint64(binary.LittleEndian.Uint32(memory[at+blockSize:]))
	}
	return at == end
}

// joinFree makes each run of free neighbours one free block, in a memory laid
// out as it knows, and answers how many went into the one before.
func joinFree(memory []byte) (joined int) {
	end, before := blocksEnd(memory), uint64(0)
	for at := uint64(kernelBlocks); at < end; {
		size := uint64(binary.LittleEndian.Uint32(memory[at+blockSize:]))
		next := at + blockRecord + size
		switch {
		case memory[at] != blockFree:
			before = 0
		case before == 0:
			before = at
		default:
			binary.LittleEndian.PutUint32(memory[before+blockSize:], uint32(next-before-blockRecord))
			joined++
		}
		at = next
	}
	return joined
}
