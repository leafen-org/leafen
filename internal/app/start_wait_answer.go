package app

import "sync/atomic"

// A start that waits for another program to let go of the data
// (held_files.go) says so where an update says its steps
// (schema_migration_answer.go), so no one takes a server that waits for one
// that is down: the desktop app's window reads StartWaits, and `leafen serve`
// on plain HTTP answers on its address meanwhile.

const updateStepWaiting = "waiting"

// startsWaiting counts the waits under way.
var startsWaiting atomic.Int64

// StartWaits says whether this process' start waits for another program to
// let go of the data.
func StartWaits() bool { return startsWaiting.Load() > 0 }

// tellStartWait says the start waits, until what it gives back is called.
func tellStartWait() (done func()) {
	startsWaiting.Add(1)
	var answer *migrationAnswer
	if current := currentMigrationAnswer(); current == nil || current.takesOver(0, 0, updateStepWaiting) {
		if answer = current; current == nil {
			answer = startMigrationAnswer(0, 0, updateStepWaiting)
		}
	}
	return func() {
		startsWaiting.Add(-1)
		if answer != nil {
			answer.setStep(updateStepOpening)
		}
	}
}
