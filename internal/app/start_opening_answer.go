package app

import (
	"sync"
	"time"
)

// A start may have much to read before it serves: the log a large change left as
// the server stopped, on a NAS's disk. Its address answered nothing for as long,
// as that of a server that is down does, and after an update that was taken for a
// server the update broke. So a `leafen serve` on plain HTTP whose start takes
// longer than startOpeningSaid says on its address that it opens its data
// (schema_migration_answer.go), until it serves or has something else to say: an
// update's steps, a wait for another program (start_wait_answer.go).

const (
	updateStepOpening = "opening"
	startOpeningSaid  = 2 * time.Second
)

// startOpening is the start's time to say so, over once the server is about to
// serve: from then on its address is the server's to listen on.
var startOpening struct {
	mu    sync.Mutex
	timer *time.Timer
	over  bool
}

// tellLongStart has the address answer once the start takes long.
func tellLongStart() {
	startOpening.mu.Lock()
	defer startOpening.mu.Unlock()
	startOpening.timer = time.AfterFunc(startOpeningSaid, func() {
		startOpening.mu.Lock()
		defer startOpening.mu.Unlock()
		if !startOpening.over && currentMigrationAnswer() == nil {
			startMigrationAnswer(0, 0, updateStepOpening)
		}
	})
}

// longStartOver ends that, as the server is about to serve.
func longStartOver() {
	startOpening.mu.Lock()
	defer startOpening.mu.Unlock()
	startOpening.over = true
	if startOpening.timer != nil {
		startOpening.timer.Stop()
	}
}

// takesOver has an answer that only says the data is being opened say a step of
// the start's instead; false for one that says something already.
func (answer *migrationAnswer) takesOver(from, to int, step string) bool {
	answer.mu.Lock()
	defer answer.mu.Unlock()
	if answer.step != updateStepOpening || answer.failed != "" {
		return false
	}
	answer.from, answer.to, answer.step = from, to, step
	return true
}
