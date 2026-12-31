package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A restore's note is left only over data put together whole and made
// durable (leaveRestoreNote), and a start follows it only while that data is
// there: on Windows the put-together data's sync failed, the note was left
// anyway and the data taken away, and the next start moved the person's
// data aside and then couldn't start at all, "moving the restored data in:
// open …\staged: The system cannot find the file specified." (2026-11-19).
// A start that finds such a note moves nothing, or puts back what it moved,
// starts on the data it held, and says so: in its log and, until a restore
// finishes or a week passes, on the backup screen.

const (
	restoreFailedName = "failed.json"
	// restorePhasePuttingBack is a note whose restore couldn't finish, with
	// the data from before on its way back.
	restorePhasePuttingBack = "putting-back"
	// restoreFailedHeld is the cause of a restore that another program kept
	// from switching the data, holding it (held_files.go).
	restoreFailedHeld = "held"
	// restoreFailedLegalHold is the cause of a reset kept back by a legal hold
	// put in force between its asking and the start.
	restoreFailedLegalHold = "legalHold"
)

// restoreFailureCause is why a restore couldn't finish, where it is for the
// person to know, "" for anything else.
func restoreFailureCause(err error) string {
	if errors.As(err, new(dataFileHeld)) {
		return restoreFailedHeld
	}
	if errors.Is(err, errLegalHoldPreventsPermanentDelete) {
		return restoreFailedLegalHold
	}
	return ""
}

// restoreFailure is a restore, or its undoing, that couldn't finish.
type restoreFailure struct {
	Kind        string `json:"kind"`
	Snapshot    string `json:"snapshot"`
	RequestedAt int64  `json:"requestedAt"`
	FailedAt    int64  `json:"failedAt"`
	// Cause is why, where it is for the person to know: another program held
	// the data (restoreFailedHeld), a legal hold keeps it
	// (restoreFailedLegalHold), "" for anything else.
	Cause string `json:"cause,omitempty"`
	// Kept is the work's folder holding the data the start refused, kept
	// as long as the word (restore_start_refused.go).
	Kept string `json:"kept,omitempty"`
}

// leaveRestoreNote makes the put-together data at staged durable and only
// then leaves the note the next start follows, last, as the start acts on
// it; the notes a step of first writes come after the sync too. A note the
// failure left goes again, so it never names data its caller takes away.
func leaveRestoreNote(staged, work string, pending pendingRestore, first ...func() error) error {
	if err := dropServerAddresses(staged); err != nil {
		return err
	}
	sync := syncRestoredTree
	if pending.filesSettled {
		sync = syncRestoredBeside
	}
	if err := errors.Join(syncStoragePart(restoreWorkDataDir(work), staged, pending.filesSettled), sync(staged, syncWritten)); err != nil {
		return err
	}
	for _, step := range first {
		if err := step(); err != nil {
			return err
		}
	}
	if err := writeRestoreFile(work, restorePendingName, pending); err != nil {
		return errors.Join(err, removeIfThere(filepath.Join(work, restorePendingName)))
	}
	return nil
}

// settleBrokenRestore says whether the note's restore can't go on, its data
// to come in not all there, and if so moves the data from before back where
// it moved any, sets the note aside and records why.
func settleBrokenRestore(dataDir, work string, pending pendingRestore, now time.Time) (bool, error) {
	source, keep := filepath.Join(work, pending.Source), filepath.Join(work, pending.Keep)
	stays := append([]string{core.LocalBackupsDirName}, restoreStaysPut...)
	// A reset brings no data in, so none is missing; what it moves is its
	// own part (server_reset_start.go).
	if pending.Kind == restoreKindReset && (pending.Phase == restorePhaseReady || pending.Phase == restorePhaseMovingIn) {
		return false, nil
	}
	switch pending.Phase {
	case restorePhaseReady:
		if holdsServerData(source) {
			return false, nil
		}
	case restorePhaseMovingIn:
		// Its data.db is either still to come in or in already.
		if holdsServerData(source) || holdsServerData(dataDir) {
			return false, nil
		}
		// What came in of it goes back out; the note then says the data
		// from before comes back, so a start cut off partway goes on.
		if err := moveDataAside(dataDir, source, stays...); err != nil {
			return true, fmt.Errorf("moving a restore that isn't all there back out: %w", err)
		}
		pending.Phase = restorePhasePuttingBack
		if err := writeRestoreFile(work, restorePendingName, pending); err != nil {
			return true, err
		}
	case restorePhaseRefused:
		// The start refused what came in: it goes aside, whole (restore_start_refused.go).
		if err := os.MkdirAll(source, 0o700); err != nil {
			return true, err
		}
		left, err := restoreLeftInPlace(pending, dataDir)
		if err != nil {
			return true, err
		}
		if err := moveDataAside(dataDir, source, left...); err != nil {
			return true, fmt.Errorf("moving a restore the start refused back out: %w", err)
		}
		if err := errors.Join(syncPath(source), syncPath(dataDir)); err != nil {
			return true, err
		}
		pending.Phase = restorePhasePuttingBack
		if err := writeRestoreFile(work, restorePendingName, pending); err != nil {
			return true, err
		}
	case restorePhasePuttingBack:
	default:
		return false, nil
	}
	if pending.Phase == restorePhasePuttingBack {
		if _, err := os.Stat(keep); !errors.Is(err, fs.ErrNotExist) {
			if err := moveDataIn(dataDir, keep, stays...); err != nil {
				return true, fmt.Errorf("putting the data from before the restore back: %w", err)
			}
		}
		if err := errors.Join(syncPath(dataDir), removeIfThere(keep)); err != nil {
			return true, err
		}
	}
	failure := restoreFailure{
		Kind: pending.Kind, Snapshot: pending.Snapshot, RequestedAt: pending.RequestedAt, FailedAt: now.UnixMilli(),
	}
	refused := restoreRefusedPattern.MatchString(pending.Source)
	if refused {
		failure.Kept = pending.Source
		if err := settleRefusedRestoreRecord(work, pending); err != nil {
			return true, err
		}
	}
	if err := writeRestoreFile(work, restoreFailedName, failure); err != nil {
		return true, err
	}
	// Put together here and not all there, it is of no use; data kept from
	// before an earlier restore stays to its time.
	if pending.Source == restoreStagedName {
		if err := dropRestoreFolder(source); err != nil {
			return true, err
		}
	}
	if err := errors.Join(os.Remove(filepath.Join(work, restorePendingName)), syncPath(work)); err != nil {
		return true, err
	}
	if refused {
		what := "the restore"
		if pending.Kind == restoreKindUndo {
			what = "undoing the restore"
		} else if pending.Kind == restoreKindReset {
			what = "the server's reset"
		}
		log.Printf("leafen: %s asked for before the server stopped couldn't finish, as the start refused the data "+
			"it brought (%s); the server starts on the data it held before, and the refused data stays a week in %s",
			what, pending.Refusal, filepath.Join(work, pending.Source))
		return true, nil
	}
	log.Printf("leafen: the restore asked for before the server stopped couldn't finish, as the data put together for it "+
		"isn't all there; nothing was restored, and the server starts on the data it held before (%s)", work)
	return true, nil
}

// readRestoreFailure is a restore that couldn't finish, while the screen
// still tells it.
func readRestoreFailure(dataDir string) *restoreFailure {
	failure := restoreFailure{}
	if err := readRestoreFile(filepath.Join(restoreWorkDir(dataDir), restoreFailedName), &failure); err != nil {
		return nil
	}
	return &failure
}

// expireRestoreFailure lets go of the word of a restore that couldn't finish
// a week on, as of the data kept from before one.
func expireRestoreFailure(work string, now time.Time) error {
	failure := restoreFailure{}
	if err := readRestoreFile(filepath.Join(work, restoreFailedName), &failure); err != nil ||
		now.Sub(time.UnixMilli(failure.FailedAt)) <= restoreKeepFor {
		return nil
	}
	return forgetRestoreFailure(work)
}

// removeIfThere removes a file or an empty folder, if there is one.
func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
