package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A restore's data comes in as the server starts (applyPendingRestore), and
// the rest of that start may still refuse it: a migration of this version
// that fails on it, a check the start makes. Such a start doesn't leave the
// server on data it can't open with the data it held set aside out of reach
// (2026-12-11: a backup this version couldn't bring up to date, restored on
// a server in use, left it waiting on that backup's data, and each start
// again the same, while its own data sat in the restore's work folder). The
// data that came in goes aside instead, kept a week as the data from before
// a restore is; the data held before comes back in its place, with the
// record of the last restore as it was; the backup screen says the restore
// couldn't finish (restoreFailure); and the start goes on with the data it
// held. Each step is a move the restore's note names first, so a start cut
// off partway finishes it the next time (settleBrokenRestore). The same holds
// for a restore's undoing, whose data from before stays until its start went
// through (finishAppliedRestore).

const restorePhaseRefused = "refused"

// restoreRefusedPattern names the folder of the work that keeps a refused
// restore's data.
var restoreRefusedPattern = regexp.MustCompile(`^refused-[0-9]{13}$`)

// restoreBeforeStart is what a start goes by once a restore's data came in:
// the note it follows, and the record of the last restore before it, which a
// refusal puts back.
type restoreBeforeStart struct {
	pending *pendingRestore
	state   json.RawMessage
}

func readRestoreBeforeStart(dataDir string) restoreBeforeStart {
	before := restoreBeforeStart{}
	work := restoreWorkDir(dataDir)
	pending := pendingRestore{}
	if readRestoreFile(filepath.Join(work, restorePendingName), &pending) == nil {
		before.pending = &pending
		if pending.Phase == restorePhaseIn {
			// The record there now is this one's.
			before.state = pending.PriorState
			return before
		}
	}
	// dropped read: a record that can't be read is put back as none
	if raw, err := os.ReadFile(filepath.Join(work, restoreStateName)); err == nil && json.Valid(raw) {
		before.state = raw
	}
	return before
}

// restoredDataOpening is set while a start opens data a restore brought in. An
// update that fails then is that data's, and the server goes on with the data
// from before: said as the server's, it told whoever asked meanwhile to go back
// to an earlier version on a folder that holds other data by the time they do.
var restoredDataOpening atomic.Bool

// restoreRefusedByStart says whether a start's failure, once a restore's data
// came in, is that data's: not one of a folder another server holds.
func restoreRefusedByStart(applied bool, err error) bool {
	return applied && err != nil && !errors.Is(err, errServerDataInUse)
}

// putBackRefusedRestore sets the data the start refused aside and puts the
// data held before back, for the start to go on with.
func putBackRefusedRestore(app core.App, before restoreBeforeStart, cause error, now time.Time) error {
	if before.pending == nil {
		return errors.New("the restore's note is gone")
	}
	dataDir := app.DataDir()
	// What the start opened lets go of the data; an update that failed was
	// the refused data's, not that of the data held before.
	if err := app.ClearBootstrap(); err != nil {
		return err
	}
	if answer := currentMigrationAnswer(); answer != nil {
		answer.close()
	}
	// No command opens the data meanwhile (server_start_work.go).
	release, err := takeDataOpeningTurn(dataDir)
	if err != nil {
		return err
	}
	defer release()
	holdUpdateFailure(nil)
	forgetUpdateFailure(dataDir)
	pending := *before.pending
	pending.Phase, pending.Source = restorePhaseRefused, "refused-"+restoreStamp(now)
	pending.PriorState, pending.Refusal = before.state, cause.Error()
	work := restoreWorkDir(dataDir)
	if err := writeRestoreFile(work, restorePendingName, pending); err != nil {
		return err
	}
	_, err = settleBrokenRestore(dataDir, work, pending, now)
	return err
}

// settleRefusedRestoreRecord puts the record of the last restore back as it
// was before the refused one.
func settleRefusedRestoreRecord(work string, pending pendingRestore) error {
	if len(pending.PriorState) == 0 {
		return removeIfThere(filepath.Join(work, restoreStateName))
	}
	return writeFileDurably(work, restoreStateName, pending.PriorState)
}

// finishAppliedRestore lets go, once the start went through, of what only a
// refusal would have put back: the restored data an undoing took out, and
// the data a reset emptied the server of, which its backup holds.
func finishAppliedRestore(dataDir string, before restoreBeforeStart) error {
	if before.pending == nil || (before.pending.Kind != restoreKindUndo && before.pending.Kind != restoreKindReset) ||
		!restoreFolderPattern.MatchString(before.pending.Keep) {
		return nil
	}
	// The data from before an earlier restore goes with a reset too: there
	// is nothing left to undo.
	if before.pending.Kind == restoreKindReset {
		work := restoreWorkDir(dataDir)
		if _, state, err := readRestoreStatus(dataDir); err == nil && state != nil {
			if asideOf(work, *state).Held {
				state.Before = ""
			}
			if err := errors.Join(releaseRestoreKeep(work, *state), removeIfThere(filepath.Join(work, restoreStateName))); err != nil {
				return err
			}
		}
		if err := dropRestoreAsides(work); err != nil {
			return err
		}
	}
	work, folder := restoreWorkDir(dataDir), before.pending.Keep
	// A reset isn't made while anything is held (resetKeptBack).
	held := before.pending.Kind == restoreKindUndo && heldAside(work, folder)
	if before.pending.KeepsUndone || held {
		return keepUndone(work, folder, time.Now(), before.pending.KeepsUndone, held)
	}
	return dropRestoreFolder(filepath.Join(work, folder))
}

// forgetRestoreFailure lets go of the word of a restore that couldn't finish
// and of the data a start refused, kept with it.
func forgetRestoreFailure(work string) error {
	failure := restoreFailure{}
	if err := readRestoreFile(filepath.Join(work, restoreFailedName), &failure); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return removeIfThere(filepath.Join(work, restoreFailedName))
	}
	if restoreRefusedPattern.MatchString(failure.Kept) {
		if err := dropRestoreFolder(filepath.Join(work, failure.Kept)); err != nil {
			return err
		}
	}
	return removeIfThere(filepath.Join(work, restoreFailedName))
}

// setupRestoreRefused says, on a server not yet set up, that the restore its
// first setup asked for couldn't finish at the start, and none waits again,
// and why (restoreFailure's Cause).
func setupRestoreRefused(dataDir string) (bool, string) {
	pending, _, err := readRestoreStatus(dataDir)
	if err != nil || pending != nil {
		return false, ""
	}
	failure := readRestoreFailure(dataDir)
	if failure == nil {
		return false, ""
	}
	return true, failure.Cause
}
