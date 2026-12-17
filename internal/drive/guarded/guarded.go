// Package guarded runs the drive's work outside a request — a goroutine of
// its own — so that a panic in it, a defect in one piece of work, ends that
// work and not the server: the panic is logged with its stack, as the
// server's own guard logs one (internal/app/panic_guard.go), and the caller
// says what is left to do — a one-time piece of work fails as its kind
// fails, a loop rests and starts again.
package guarded

import (
	"fmt"
	"log"
	"runtime/debug"
	"time"
)

// Rest is how long a loop that panicked waits before it starts again.
const Rest = time.Minute

// Run runs work, a panic in it logged rather than ending the server, and
// says whether it panicked.
func Run(where string, work func()) (panicked bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			panicked = true
			log.Printf("drive: %s stopped on a defect: %v\n%s", where, recovered, debug.Stack())
		}
	}()
	work()
	return false
}

// Note logs a panic that work's own deferred cleanup recovered, as Run logs
// one, and says whether there was one: Note(where, recover()).
func Note(where string, recovered any) bool {
	if recovered == nil {
		return false
	}
	log.Printf("drive: %s stopped on a defect: %v\n%s", where, recovered, debug.Stack())
	return true
}

// Go runs work on a goroutine of its own, guarded.
func Go(where string, work func()) {
	go Run(where, work)
}

// Error runs work, a panic in it logged and given as its error.
func Error(where string, work func() error) (err error) {
	if Run(where, func() { err = work() }) {
		return fmt.Errorf("drive: %s stopped on a defect", where)
	}
	return err
}
