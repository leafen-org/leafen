package app

import (
	"sync"
	"time"
)

// A long write made of many alike things — the pages a wiki takes in or gives
// back, the pages an agent makes at once — goes in steps, each a transaction
// of its own, so that the writes waiting behind it go between them: the write
// connection is lent in the order it is asked for (sqlite_write_gate.go), so
// whoever asked while a step was written comes before the next. A step of one
// size whatever the computer held the connection a tenth of a second on a
// quick one and most of a second on a small server; its size follows the time
// the steps before it took instead, aiming at writeStepTime wherever it runs.

const (
	// writeStepTime is how long a step means to hold the write connection.
	writeStepTime = 80 * time.Millisecond
)

// writeSteps is the size of a kind of long write's steps, kept from one step
// and one such write to the next.
type writeSteps struct {
	// first is how many things the first step takes, nothing yet known, and
	// least the fewest any takes, however slow: each step has a cost of its
	// own besides, which steps of one would pay for every one of them.
	first, least int

	mu   sync.Mutex
	size int
}

// next is how many things the next step takes, most at most.
func (steps *writeSteps) next(most int) int {
	steps.mu.Lock()
	defer steps.mu.Unlock()
	if steps.size == 0 {
		steps.size = steps.first
	}
	return min(max(steps.size, steps.least), most)
}

// took says a step of count things held the write connection for held. One
// that held it long makes the next as much smaller at once; a quick one lets
// it grow, to twice as many as it took at most, so a short last step says
// nothing of more.
func (steps *writeSteps) took(count int, held time.Duration) {
	if count <= 0 || held <= 0 {
		return
	}
	steps.mu.Lock()
	defer steps.mu.Unlock()
	fits := int(float64(count) * float64(writeStepTime) / float64(held))
	if fits >= count {
		fits = max(steps.size, min(fits, 2*count))
	}
	steps.size = max(fits, steps.least)
}
