package app

import (
	"runtime/debug"
	"runtime/metrics"
)

// The Go runtime keeps its memory under the high mark less what the server
// holds outside it: SQLite's data connections — each with the schema, the
// statements it keeps compiled and its page cache — and what the system
// keeps for the server. Kept under the high mark alone, the runtime counted
// as if it held all of the server's memory, and let its heap grow to it
// while the rest stood beside it (2026-12-21: in a 512 MiB container a
// moved workspace's long page held about 130 MiB outside the runtime while
// the runtime, under its 371 MiB, grew to 351 MiB; the server came to 483
// MiB, and before, past its limit). Each reading of the memory sets the
// runtime's limit again (memory_pressure.go); it collects sooner when the
// rest holds more, and never under a quarter of the mark, where it would
// do little but collect.

// goRuntimeLimitStep is how far the runtime's limit moves before it is set
// again.
const goRuntimeLimitStep = 4 * memoryMiB

type goRuntimeLimit struct {
	set     int64
	samples [2]metrics.Sample
}

// keepWithin sets the runtime's limit for a reading of the server's memory.
func (runtimeLimit *goRuntimeLimit) keepWithin(snapshot memorySnapshot) {
	if runtimeLimit == nil || snapshot.LimitBytes <= 0 {
		return
	}
	held, read := runtimeLimit.held()
	if !read {
		return
	}
	high := memoryHighThreshold(snapshot.LimitBytes)
	outside := max(snapshot.WorkingSetBytes-held, 0)
	limit := max(high-outside, high/4)
	if limit > runtimeLimit.set-goRuntimeLimitStep && limit < runtimeLimit.set+goRuntimeLimitStep {
		return
	}
	runtimeLimit.set = limit
	debug.SetMemoryLimit(limit)
}

// held is the memory the Go runtime holds from the system now: all it
// mapped less what it gave back.
func (runtimeLimit *goRuntimeLimit) held() (int64, bool) {
	runtimeLimit.samples[0].Name = "/memory/classes/total:bytes"
	runtimeLimit.samples[1].Name = "/memory/classes/heap/released:bytes"
	metrics.Read(runtimeLimit.samples[:])
	total, released := runtimeLimit.samples[0].Value, runtimeLimit.samples[1].Value
	if total.Kind() != metrics.KindUint64 || released.Kind() != metrics.KindUint64 {
		return 0, false
	}
	return int64(total.Uint64() - min(released.Uint64(), total.Uint64())), true
}
