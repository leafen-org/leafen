package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A write known to take long is one that has to stand together however long
// it is: a page's content replaced from Markdown (writeRoomWhole). The writes
// waiting behind it aren't refused as busy after writeConnectionWait, as
// behind any other: the one ahead is at work and will end, and refused, a
// person's edit would be said not saved for as long as a long page took to be
// replaced on a small server. They wait on, writeConnectionWait at a time,
// writeConnectionLongWait in all.

const writeConnectionLongWait = 2 * time.Minute

// tellLongWrite says the transaction holding app's write connection is known
// to take long.
func tellLongWrite(app core.App) {
	gate := writeConnectionGateOf(app)
	if gate == nil {
		return
	}
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.holder != nil {
		gate.holder.long.Store(true)
	}
}

// waitsOnBehindLong is until when a write whose wait is over waits on, as one
// known to take long holds the connection: longest at most.
func (gate *writeConnectionGate) waitsOnBehindLong(longest time.Time) (time.Time, bool) {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	now := time.Now()
	if gate.holder == nil || !gate.holder.long.Load() || !now.Before(longest) {
		return time.Time{}, false
	}
	if on := now.Add(writeConnectionWait); on.Before(longest) {
		return on, true
	}
	return longest, true
}
