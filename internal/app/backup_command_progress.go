package app

import (
	"context"
	"fmt"
	"io"
	"time"
)

// A backup or a restore from the command line runs for as long as its data is
// large — an hour and more for half a million files — and said nothing until
// its receipt, so nobody could tell one at work from one that hangs. It says
// how far it has got now and then, on the error output, as the receipt alone
// is the command's output; a short one has said nothing by the time it is
// done.

// commandSaidEvery is how often it says so.
const commandSaidEvery = 15 * time.Second

// What a command does before its first step.
const (
	commandChecksBackup = "checking the backup"
	commandCountsFiles  = "counting the files to back up"
)

// sayCommandProgress has a backup or a restore run with the context it answers
// say on out how far it has got, first what it does before its first step,
// until the call it answers with.
func sayCommandProgress(ctx context.Context, out io.Writer, first string) (context.Context, func()) {
	progress := &backupProgress{}
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		look := time.NewTicker(commandSaidEvery)
		defer look.Stop()
		for {
			select {
			case <-done:
				return
			case <-look.C:
				fmt.Fprintln(out, "leafen: "+commandProgressSaid(*progress.snapshot(), first))
			}
		}
	}()
	return withBackupProgress(ctx, progress), func() {
		close(done)
		<-ended
	}
}

// commandProgressSaid is a backup's or a restore's progress in words.
func commandProgressSaid(view administratorBackupProgress, first string) string {
	said := first
	switch view.Step {
	case backupProgressStepDatabase:
		said = "putting the databases back"
	case backupProgressStepFiles:
		said = "putting the files back"
	case backupProgressStepFinishing:
		return "making sure the disk has what was put back"
	case backupProgressStepArchive:
		said = "packing the files"
	case backupProgressStepWrite:
		said = "writing the backup file"
	case backupProgressStepCheck:
		return "checking the backup file"
	}
	if view.FilesTotal > 1 {
		said += fmt.Sprintf(": %d of %d files", view.FilesDone, view.FilesTotal)
	}
	if view.BytesTotal >= 1<<20 {
		said += fmt.Sprintf(", %s of %s", dataDiskAmount(uint64(view.BytesDone)), dataDiskAmount(uint64(view.BytesTotal)))
	}
	return said
}
