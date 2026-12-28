package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// A restore's data that the version which restored it never opened: up to
// 0.10.2 a restore's note went as the data was in, so a start cut off then
// left data no later start took for a restore's. Where that version couldn't
// bring it up to date either, it kept the server from starting for good, with
// the data from before in the restore's folder. Such data is at an earlier
// schema than the one aside, which the version that restored it ran on.
//
// With nothing written in it since, this start goes on with it as with a
// restore of its own: it is finished and marked, or the data from before comes
// back (restore_start_refused.go). But the page of a failed update says to
// start the version run before again, on that folder: what was written there
// since is in no other place, so it is never switched for the data from before.
// Then both are kept: the data from before doesn't go with its week while the
// data in place hasn't opened, and once it couldn't be brought up to date it
// takes a name no version lets go of by itself, as the version to go back to
// may be one that would; the failure says where it is (updateFailure), and so
// does each one after it, for as long as the data is there and no other restore
// came since.

// restoreKeptPrefix names data from before a restore that only a person lets
// go of.
const restoreKeptPrefix = "kept-"

var restoreKeptPattern = regexp.MustCompile(`^` + restoreKeptPrefix + `[0-9]{13}$`)

// unopenedRestore is the record of a restore whose data the version that
// restored it never opened, nil for none; an error where that can't be read.
func unopenedRestore(dataDir string) (*restoredState, error) {
	work, state := restoreWorkDir(dataDir), restoredState{}
	if _, err := os.Lstat(filepath.Join(work, restorePendingName)); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := readRestoreFile(filepath.Join(work, restoreStateName), &state); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	before := filepath.Join(work, state.Before)
	if !restoreFolderPattern.MatchString(state.Before) || !holdsServerData(before) || !holdsServerData(dataDir) {
		return nil, nil
	}
	came, err := dataSchemaBeside(dataDir)
	if err != nil {
		return nil, err
	}
	held, err := dataSchemaBeside(before)
	if err != nil || came == 0 || came >= held {
		return nil, err
	}
	return &state, nil
}

// takeUpUnmarkedRestore leaves again the note of a restore whose data was never
// opened, for this start to go on from there; data that was used since stays as
// it is.
func takeUpUnmarkedRestore(dataDir string) error {
	if err := settleKeptFromBefore(dataDir); err != nil {
		return err
	}
	state, err := unopenedRestore(dataDir)
	if err != nil || state == nil {
		return err
	}
	if openedSince(dataDir, time.UnixMilli(state.RestoredAt)) {
		log.Printf("leafen: the data of the backup %s was used since it was restored, before this version opened it: it stays, and so does the data from before", state.Snapshot)
		return nil
	}
	epoch, err := newDataEpoch()
	if err != nil {
		return err
	}
	log.Printf("leafen: the restore of the backup %s was cut off before its data opened; this start goes on with it", state.Snapshot)
	// A replica taken over is named as one (replicaRestoreName, takeOver), and goes on where its primary was.
	takesOver := strings.HasPrefix(state.Snapshot, standbySnapshotPrefix) || strings.HasPrefix(state.Snapshot, "replica-")
	return writeRestoreFile(restoreWorkDir(dataDir), restorePendingName, pendingRestore{Kind: restoreKindRestore, Phase: restorePhaseIn, Epoch: epoch,
		Snapshot: state.Snapshot, Source: restoreStagedName, Keep: state.Before, RequestedAt: state.RestoredAt, TakesOver: takesOver, Without: state.Without})
}

// openedSince is whether a server opened the data after the time given, or
// something was written in it. What can't be read is taken for a yes.
func openedSince(dataDir string, since time.Time) bool {
	if started, err := serverStartedSince(dataDir, since); err != nil || started {
		return true
	}
	written, err := rowsWrittenSince(dataDir, since)
	return err != nil || written
}

// serverStartedSince is whether a server served the data after the time given:
// every version notes its start in the data folder once the data is open
// (noteServerBuildStart), and a backup holds that note as it was.
func serverStartedSince(dataDir string, since time.Time) (bool, error) {
	seen := []serverBuildSeen{}
	raw, err := os.ReadFile(filepath.Join(dataDir, serverBuildsFile))
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(raw, &seen); err != nil {
		return false, err
	}
	if len(seen) == 0 {
		return false, errors.New("no start of a server is noted")
	}
	return slices.ContainsFunc(seen, func(build serverBuildSeen) bool {
		return max(build.FirstStartedAt, build.LastStartedAt) >= since.UnixMilli()
	}), nil
}

// rowsWrittenSince is whether data.db has a page changed, a setting of the
// server changed or a migration applied after the time given: a command of
// another version writes with no server started.
func rowsWrittenSince(dataDir string, since time.Time) (bool, error) {
	database, err := openDataBeside(dataDir)
	if err != nil {
		return false, err
	}
	defer database.Close()
	for _, kind := range []struct {
		table, newest string
		after         any
	}{
		{"leafen_pages", `SELECT EXISTS(SELECT 1 FROM leafen_pages WHERE updated >= ?)`, since.UTC().Format("2006-01-02 15:04:05.000Z")},
		{"leafen_server_settings_audit_events", `SELECT EXISTS(SELECT 1 FROM leafen_server_settings_audit_events WHERE created_at >= ?)`, since.UnixMilli()},
		{productMigrationsTable, `SELECT EXISTS(SELECT 1 FROM ` + productMigrationsTable + ` WHERE applied_at >= ?)`, since.UTC().Format("2006-01-02T15:04:05")},
	} {
		tables, found := 0, false
		if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, kind.table).Scan(&tables); err != nil {
			return false, err
		}
		if tables == 0 {
			continue
		}
		if err := database.QueryRow(kind.newest, kind.after).Scan(&found); err != nil || found {
			return found, err
		}
	}
	return false, nil
}

// restoreKeepWaits is whether what a restore put aside stays past its week, as
// the data in place hasn't opened: it never did here, or an update failed on it
// and no server served it since.
func restoreKeepWaits(dataDir string) bool {
	state, err := unopenedRestore(dataDir)
	if err != nil || state != nil { // dropped read: unread, nothing is let go of
		return true
	}
	raw, err := os.ReadFile(updateFailurePath(dataDir))
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	failure := updateFailure{}
	if json.Unmarshal(raw, &failure) != nil {
		return true
	}
	failedAt, err := time.Parse(time.RFC3339Nano, failure.FailedAt)
	if err != nil {
		return true
	}
	started, err := serverStartedSince(dataDir, failedAt)
	return err != nil || !started
}

// keepFromBefore has the data from before a restore kept until a person lets go
// of it, where what the restore brought back was used since and this start
// couldn't bring it up to date. It gives back where in the data folder that is,
// also where an earlier start kept it, "" for any other data.
func keepFromBefore(dataDir string) (string, error) {
	state, err := unopenedRestore(dataDir)
	if err != nil {
		return "", err
	}
	if state == nil {
		return standingFromBefore(dataDir)
	}
	work := restoreWorkDir(dataDir)
	kept := filepath.Join(work, keptFromBefore(state.Before))
	if err := os.Rename(filepath.Join(work, state.Before), kept); err != nil {
		return "", err
	}
	return placeInData(dataDir, kept), settleKeptFromBefore(dataDir)
}

// standingFromBefore is where an earlier start kept the data from before the
// last restore, "" for none. The restore's record went as it was kept, so where
// there is one, or a restore to go on with, another came since and the data in
// place isn't what that data was put aside for.
func standingFromBefore(dataDir string) (string, error) {
	work := restoreWorkDir(dataDir)
	for _, note := range []string{restorePendingName, restoreStateName} {
		if _, err := os.Lstat(filepath.Join(work, note)); err == nil || !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	entries, err := os.ReadDir(work)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	// By name, so by the time of the restore: the last is the last one's.
	for _, entry := range slices.Backward(entries) {
		if kept := filepath.Join(work, entry.Name()); entry.IsDir() && restoreKeptPattern.MatchString(entry.Name()) && holdsServerData(kept) {
			return placeInData(dataDir, kept), nil
		}
	}
	return "", nil
}

// placeInData is a path as it is said, from the data folder on.
func placeInData(dataDir, path string) string {
	if place, err := filepath.Rel(dataDir, path); err == nil {
		path = place
	}
	return filepath.ToSlash(path)
}

// startCouldntOpen is a start's error with where the data from before a restore
// is, for a start that notes no failed update of its own (noteUpdateFailure):
// the desktop app's, which says it in its log.
func startCouldntOpen(dataDir string, cause error) error {
	if !strings.HasPrefix(cause.Error(), migrationFailureCode(cause)) {
		return cause
	}
	place, err := keepFromBefore(dataDir)
	if place != "" {
		cause = fmt.Errorf("%w (the data from before the last restore is kept in %s in the data folder)", cause, place)
	}
	if err != nil {
		return errors.Join(cause, fmt.Errorf("keeping the data from before the restore: %w", err))
	}
	return cause
}

func keptFromBefore(folder string) string {
	return restoreKeptPrefix + strings.TrimPrefix(folder, restoreBeforePrefix)
}

// settleKeptFromBefore finishes what keepFromBefore began: the kept data's part
// of the files takes its name (restore_storage_disk.go), and the record goes, as
// there is nothing left by its name to undo the restore with.
func settleKeptFromBefore(dataDir string) error {
	work, state := restoreWorkDir(dataDir), restoredState{}
	if err := readRestoreFile(filepath.Join(work, restoreStateName), &state); err != nil || !restoreFolderPattern.MatchString(state.Before) {
		// dropped read: a record that doesn't read is told by whoever goes by it
		return nil
	}
	kept := filepath.Join(work, keptFromBefore(state.Before))
	if !holdsServerData(kept) {
		return nil
	}
	return errors.Join(nameStoragePart(dataDir, kept), removeIfThere(filepath.Join(work, restoreStateName)), syncPath(work))
}
