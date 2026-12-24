package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/datafiles"
)

// A restore turned away for what it was given — nothing at the path, no
// receipt or a wrong one, a list that isn't a backup's, a folder that holds
// no snapshot, a password file that isn't there — or for a target holding
// the operator's own files, is turned away before the server's start: the
// start makes the target's databases and brings them up to date, seconds of
// work (about four times as long on a small server's CPU) that the refusal
// only took away again — and a refusal for the password file left them
// there. The command line is read for it ahead of the run, with the same
// checks as the command's own (checkRestoreGiven, restoreTargetForeignEntry);
// that the target's database holds nothing yet is still checked once it is
// open. What was checked is what the command then restores: a zip's digest
// isn't taken twice, nor a sealed snapshot's key worked out twice. A
// replica's restore is checked as it runs; its password file is read before.
// Into a folder that holds no database the restore runs without the start,
// these checks first (restore_before_start_run.go).

// restoreGiven is what restore was given, checked: a backup zip whose
// receipt matched and whose list reads, or a snapshot folder opened with its
// list checked.
type restoreGiven struct {
	checked  bool
	path     string
	snapshot *scheduledBackupSnapshotSource
	manifest datafiles.Manifest
	bytes    int64
	sha256   string
	size     int64
	modified time.Time
}

// checkRestoreGiven checks what restore was given for the data folder dir,
// until ctx ends.
func checkRestoreGiven(ctx context.Context, dir, input, expectedSHA256 string, secret scheduledBackupSecret) (restoreGiven, error) {
	inputPath, err := filepath.Abs(strings.TrimSpace(input))
	if err != nil || strings.TrimSpace(input) == "" {
		return restoreGiven{}, errors.New("input path is required")
	}
	expectedSHA256 = strings.ToLower(strings.TrimSpace(expectedSHA256))
	info, err := os.Stat(inputPath)
	if err != nil || info.IsDir() {
		source, err := openRestoreFolderOrNothing(dir, inputPath, expectedSHA256, secret, err)
		if err != nil {
			return restoreGiven{}, err
		}
		return restoreGiven{checked: true, path: inputPath, snapshot: &source}, nil
	}
	if !sha256Pattern.MatchString(expectedSHA256) {
		return restoreGiven{}, errors.New("a valid backup SHA-256 receipt is required")
	}
	if pathWithin(dir, inputPath) {
		return restoreGiven{}, errors.New("input path must be outside the Leafen data root")
	}
	actualSHA256, bytesRead, err := fileSHA256Until(ctx, inputPath)
	if err != nil {
		return restoreGiven{}, err
	}
	if actualSHA256 != expectedSHA256 {
		return restoreGiven{}, fmt.Errorf("backup SHA-256 receipt does not match: the file's is %s; give --sha256 the one its backup printed, or copy the file again whole", actualSHA256)
	}
	manifest, err := readBackupArchive(inputPath)
	if err != nil {
		return restoreGiven{}, err
	}
	return restoreGiven{checked: true, path: inputPath, manifest: manifest, bytes: bytesRead, sha256: actualSHA256,
		size: info.Size(), modified: info.ModTime()}, nil
}

// stillSo says whether what was checked still holds: a snapshot's files are
// checked as they are written, and a zip is the same file, unchanged since
// its digest was taken.
func (given restoreGiven) stillSo() bool {
	if !given.checked || given.snapshot != nil {
		return given.checked
	}
	info, err := os.Stat(given.path)
	return err == nil && info.Mode().IsRegular() && info.Size() == given.size && info.ModTime().Equal(given.modified)
}

// restoreGivenBeforeStart is restore's check of what its command line gives
// it, run before the start (noteRestoreTargetBeforeStart); what it checked
// is kept in given for the command's run.
func restoreGivenBeforeStart(pb *pocketbase.PocketBase, command *cobra.Command, given *restoreGiven) func(args []string) error {
	return func(args []string) error {
		flags, err := commandLineFlags(command, args)
		if err != nil {
			return nil // the command's own reading says what's wrong
		}
		on := func(name string) bool { value, _ := strconv.ParseBool(commandLineValue(flags, name)); return value }
		file := func(name string) string { return flags.Lookup(name).Value.String() } // as given, like the run's
		// A signal before the start is done ends the program by itself.
		return checkRestoreCommandLine(context.Background(), pb.DataDir(), restoreCommandLine{input: file("input"), sha256: file("sha256"),
			passwordFile: file("password-file"), codeFile: file("recovery-code-file"),
			replica: replicaRestoreFlags{on: on("replica"), copyApart: on("test"), takeOver: on("take-over"), without: on("without-missing")}}, given)
	}
}

// checkRestoreCommandLine checks what restore's command line gives it for
// the data folder dir before anything opens it: its password file, then
// what it restores and, as the run does once the target is open, a folder
// holding the operator's own files; one that can't be read is the run's to
// say. What it checked is kept in given.
func checkRestoreCommandLine(ctx context.Context, dir string, line restoreCommandLine, given *restoreGiven) error {
	secret, err := restoreSecretOf(line.passwordFile, line.codeFile)
	if err == nil && !line.replica.given() {
		*given, err = checkRestoreGiven(ctx, dir, line.input, line.sha256, secret)
	}
	if err == nil && !line.replica.given() {
		if foreign, readErr := restoreTargetForeignEntry(dir); readErr == nil && foreign != "" {
			err = restoreTargetForeign(foreign)
		}
	}
	if err != nil {
		return fmt.Errorf("%s: %w", errorCodeRestoreFailed, restoreStopSaid(ctx, err))
	}
	return nil
}
