package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The data a restore brings in is in another history than the one before:
// devices that knew that one must not carry it back (data_epoch.go), what the
// apps were to do later is settled, the next scheduled backup keeps its time,
// and the server's audit log has a line. All of it goes by the epoch the data
// takes once it opened, so the restore's note stays until it has it: with the
// note gone as the data was in, a start cut off before the epoch left data
// that nothing said came from a backup. A device with copies from before wasn't
// asked about them: what it hadn't sent was gone without a word, and what it
// sent was taken. The apps' reminders went out again, and the schedule, read as
// its snapshot was being made, backed up at once, which let go of the data the
// restore could be undone to. Data the next start couldn't bring up to date kept
// the server from starting, the data from before aside (2026-12-23).
//
// The note names the epoch beforehand, and the data takes it in one
// transaction with all that goes by it: a start after one cut off at any step
// goes on from there, and does none of it twice.

// noteDataIn has a restore's note say that its data is in: the epoch it takes,
// and the record of the restore before it, which this one's is to replace.
func noteDataIn(work string, pending pendingRestore) error {
	epoch, err := newDataEpoch()
	if err != nil {
		return err
	}
	pending.Phase, pending.Epoch = restorePhaseIn, epoch
	raw, err := os.ReadFile(filepath.Join(work, restoreStateName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if json.Valid(raw) {
		pending.PriorState = raw
	}
	return writeRestoreFile(work, restorePendingName, pending)
}

// settleRestoredHistory gives the data its new history as a start that brought
// it in goes through, and lets the note go: one a restore asked for here left,
// its undoing or a reset (applied, before), or that of a folder the command
// line restored (restoreEpochMarker). It does nothing for any other start.
func settleRestoredHistory(app core.App, applied bool, before restoreBeforeStart, now time.Time) error {
	work := restoreWorkDir(app.DataDir())
	note, history := restorePendingName, restoredHistory{}
	if applied {
		noted := pendingRestore{}
		if err := readRestoreFile(filepath.Join(work, note), &noted); err != nil {
			return fmt.Errorf("the restore's note: %w", err)
		}
		history = restoredHistory{epoch: noted.Epoch, made: restoredMoment(true, before, restoreEpochMarker{}), tookOver: noted.TakesOver,
			cause: dataEpochCauseOf(app.DataDir(), true, &noted, restoreEpochMarker{})}
		history.audit = func(txApp core.App) { recordRestoreAudit(txApp, true, &noted, history.cause, "") }
	} else {
		marked, made := readRestoreEpochMarker(app.DataDir())
		if !marked {
			return nil
		}
		note, history = restoreEpochMarkerName, restoredHistory{epoch: made.Epoch, made: made.Made, cause: dataEpochCauseOf(app.DataDir(), false, nil, made)}
		history.audit = func(txApp core.App) { recordRestoreAudit(txApp, false, nil, history.cause, made.Backup) }
	}
	if err := history.take(app, now); err != nil {
		return err
	}
	return errors.Join(removeIfThere(filepath.Join(work, note)), syncPath(work))
}

// restoredHistory is the history the data takes: its epoch, why, the moment
// the data is of ("" where it isn't known), whether it goes on as the server
// whose replica it took over, and the line of the audit log.
type restoredHistory struct {
	epoch, cause, made string
	tookOver           bool
	audit              func(app core.App)
}

func (history restoredHistory) take(app core.App, now time.Time) (err error) {
	if history.epoch == "" {
		// A note a version before left.
		if history.epoch, err = newDataEpoch(); err != nil {
			return err
		}
	}
	if err := keepDataMoment(app.DataDir(), history.epoch, history.made); err != nil {
		app.Logger().Warn("leafen restore: the moment the restored data is of couldn't be kept", "error", err)
	}
	if current, err := loadDataEpoch(app); err != nil || current == history.epoch {
		return err
	}
	return app.RunInTransaction(func(txApp core.App) error {
		settleScheduledBackupAfter(txApp, now, history.tookOver)
		if err := renewDataEpoch(txApp, now, history.epoch, history.cause); err != nil {
			return err
		}
		history.audit(txApp)
		return nil
	})
}
