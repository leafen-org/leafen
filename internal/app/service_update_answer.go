package app

import (
	"fmt"
	"io"
	"os"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// Once data.db is up to date the start keeps each service's file as it was
// and brings it up to this program (datafiles.Upgrade), which on a large file
// and a slow disk takes minutes. It is the same update to whoever waits for
// it, so it is told as data.db's is (schema_migration_answer.go): the address
// answers from the first file it keeps, whether data.db had anything to bring
// up or not, and the desktop and phone apps read the step (UpdateStep).

// serviceUpdate tells the start's work on the services' files.
type serviceUpdate struct {
	app core.App
	// told says that a file was kept or brought up at this start.
	told bool
}

// tell says what the start begins with a service's file, or has done.
func (update *serviceUpdate) tell(progress datafiles.Progress) {
	switch progress.Stage {
	case datafiles.StageKeeping:
		update.step(updateStepKeeping)
		fmt.Fprintf(os.Stderr, "leafen: keeping %s as it is at step %d before bringing it up to %d\n", progress.File, progress.From, progress.To)
	case datafiles.StageKept:
		how := "copied"
		if progress.Cloned {
			how = "cloned"
		}
		fmt.Fprintf(os.Stderr, "leafen: %s kept in %.1f s: %d MB, %s\n", progress.File, progress.Took.Seconds(), progress.Bytes>>20, how)
	case datafiles.StageUpgrading:
		update.step(updateStepMigrating)
	case datafiles.StageFailed:
		writeServiceUpdateStopped(os.Stderr, progress.Failure)
	}
}

// writeServiceUpdateStopped says in the server's output that a service's file
// didn't update or open, and why, as the documents' own is said there
// (waitOnFailedUpdate): whoever looks there finds the service closed and
// nothing else, the server's own log being read in its admin.
func writeServiceUpdateStopped(out io.Writer, failure datafiles.Failure) {
	fmt.Fprintf(out, "leafen: %s's data (%s) didn't open, from step %d to %d: %s %s\n"+
		"leafen: %s is under maintenance and the rest of the server serves. Once its cause is fixed, starting the server again goes on from there; "+
		"`leafen update-failure` says the way back.\n",
		failure.Service, failure.File, failure.From, failure.To, serviceUpdateReason(failure.Kind), failure.Error, failure.Service)
}

// step names the step under way, and has the address answer where it doesn't
// yet, data.db having had nothing to bring up.
func (update *serviceUpdate) step(step string) {
	update.told = true
	updateProgress.mu.Lock()
	updateProgress.step = step
	updateProgress.mu.Unlock()
	if answer := currentMigrationAnswer(); answer != nil {
		answer.setStep(step)
		return
	}
	schema, _ := dataSchemaVersion(update.app) // dropped read: shown only; unread, 0
	startMigrationAnswer(schema, schema, step)
}

// over ends it: the address answers "starting" until the server serves.
func (update *serviceUpdate) over() {
	if !update.told {
		return
	}
	updateProgress.mu.Lock()
	updateProgress.step = ""
	updateProgress.mu.Unlock()
	if answer := currentMigrationAnswer(); answer != nil {
		answer.setStep(updateStepStarting)
	}
}
