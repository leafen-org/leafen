package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"
)

// A restore into a folder that holds no database runs without the server's
// start, which would make one there, bring it up to date and hand it to the
// command only for the restore to put it aside: seconds of work at every
// restore (about four times as long on a small server's CPU), and a
// replica's own refusal — no replica in the folder, no place named, --test
// without --replica — came only after it. The command notes the folder and
// checks what it is given as the start's hook would (restore_refusal_traces.go,
// restore_input_before_start.go), then refuses or puts the backup in place. A
// folder holding a database still goes through the start, whose check sees
// rows the database's log holds that reading it unopened doesn't.

// restoreCommandLine is what restore's command line gives it.
type restoreCommandLine struct {
	input, sha256, passwordFile, codeFile string
	replica                               replicaRestoreFlags
}

// restoreRunsWithoutStart says whether command, about to run, is restore
// into a folder that holds no database.
func restoreRunsWithoutStart(pb *pocketbase.PocketBase, command *cobra.Command) bool {
	if command.Name() != "restore" || command.Parent() != pb.RootCmd {
		return false
	}
	for _, name := range []string{"data.db", "data.db-wal"} {
		if _, err := os.Lstat(filepath.Join(pb.DataDir(), name)); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	return true
}

// runRestore restores as the command line asks, into pb's data folder.
func runRestore(ctx context.Context, pb *pocketbase.PocketBase, given *restoreGiven, line restoreCommandLine) (any, error) {
	secret, err := restoreSecretOf(line.passwordFile, line.codeFile)
	if err != nil {
		return nil, err
	}
	switch {
	case line.replica.given():
		return line.replica.restore(ctx, pb, line.input, secret)
	case strings.TrimSpace(line.input) == "":
		return nil, errors.New("input path is required")
	}
	return restoreExternalBackup(ctx, pb, given, line.input, line.sha256, secret)
}

// refusedRestore is a restore's refusal as the command says it, its being
// stopped too, once what it made in its folder is taken away again.
func refusedRestore(ctx context.Context, pb *pocketbase.PocketBase, before *restoreTargetBefore, err error) error {
	return fmt.Errorf("%s: %w", errorCodeRestoreFailed, errors.Join(restoreStopSaid(ctx, err), removeRefusedRestoreTraces(pb, before, err)))
}

// restoreStopSaid is why a restore failed, or that it was stopped — but one
// that couldn't settle back says what it left itself.
func restoreStopSaid(ctx context.Context, err error) error {
	if errors.As(err, &restorePublicationError{}) {
		return err
	}
	return commandStoppedSaid(ctx, err, "nothing was restored")
}
