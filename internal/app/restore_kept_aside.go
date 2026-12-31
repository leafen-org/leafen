package app

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The data a restore or a takeover put aside (backup_restore_in_app.go) is
// kept by name, with when it was put there and how large it is.
//
// What a person's restore puts aside goes once the next scheduled backup holds
// what it brought back, 7 days at the most. A standby that takes its primary
// over puts its own data aside, and that may be the only copy there is: a
// server taken over before all of its replica had gone has what the one that
// took over never got, and following that one, and taking over from it, gave
// it that server's data for its own. The backup after that holds none of it
// either (2026-12-23: that backup took it away). So unless it had handed all of
// it over before, as a pair that is updated does, it stays for as long as
// what else of a replica is set aside (replicaAsideKept), whatever is backed
// up or restored meanwhile, unless an administrator lets go of it sooner.
//
// Data put aside with a legal hold in force in it — what was written since the
// backup is nowhere else, and a hold made since isn't in the data that came
// back — stays until an administrator deletes it, whatever comes meanwhile, a
// reset too, and nobody deletes it while a hold is in force on the server
// (server_legal_holds.go).

const restoreAsidesName = "aside.json"

type restoreAside struct {
	Folder string `json:"folder"`
	At     int64  `json:"at"`
	// TookOver is data put aside as this server took another's over, which may
	// be nowhere else.
	TookOver bool `json:"tookOver,omitzero"`
	// Held is data put aside with a legal hold in force in it.
	Held bool `json:"held,omitzero"`
	// Bytes is how much it holds, 0 until it was gone through.
	Bytes int64 `json:"bytes,omitzero"`
}

var restoreAsidesMu sync.Mutex

// keptLong is whether what the last restore put aside may be the only copy
// there is: this server took its primary over, and hadn't handed all it held to
// that one before.
func (state restoredState) keptLong() bool {
	return strings.HasPrefix(state.Snapshot, standbySnapshotPrefix) && !state.Handed
}

func (aside restoreAside) until() time.Time {
	kept := restoreKeepFor
	if aside.TookOver {
		kept = replicaAsideKept
	}
	return time.UnixMilli(aside.At).Add(kept)
}

// heldAside is whether a legal hold is in force in data put aside in a folder
// of the work, or, where that data can't say — a damaged server's, restored for
// it —, in what came back in its place.
func heldAside(work, folder string) bool {
	err := assertNoLegalHoldInFolder(context.Background(), filepath.Join(work, folder))
	if errors.Is(err, errLegalHoldUnavailable) {
		err = assertNoLegalHoldInFolder(context.Background(), restoreWorkDataDir(work))
	}
	return errors.As(err, new(serverHeldError))
}

// readRestoreAsides is the data kept aside that is still there; known is false
// where the record can't be read, and nothing is let go of by it.
func readRestoreAsides(work string) (asides []restoreAside, known bool) {
	if err := readRestoreFile(filepath.Join(work, restoreAsidesName), &asides); err != nil {
		return nil, errors.Is(err, fs.ErrNotExist)
	}
	return slices.DeleteFunc(asides, func(aside restoreAside) bool {
		_, err := os.Lstat(filepath.Join(work, aside.Folder))
		return !restoreFolderPattern.MatchString(aside.Folder) || errors.Is(err, fs.ErrNotExist)
	}), true
}

// noteRestoreAside keeps by name what the last restore put aside, also one a
// version before did.
func noteRestoreAside(work string) error {
	restoreAsidesMu.Lock()
	defer restoreAsidesMu.Unlock()
	state := restoredState{}
	if err := readRestoreFile(filepath.Join(work, restoreStateName), &state); err != nil || state.Before == "" {
		// dropped read: a record that doesn't read is told by whoever goes by it
		return nil
	}
	asides, known := readRestoreAsides(work)
	if _, err := os.Lstat(filepath.Join(work, state.Before)); err != nil || !known || !restoreFolderPattern.MatchString(state.Before) ||
		slices.ContainsFunc(asides, func(aside restoreAside) bool { return aside.Folder == state.Before }) {
		return nil
	}
	return writeRestoreFile(work, restoreAsidesName, append(asides, restoreAside{Folder: state.Before, At: state.RestoredAt,
		TookOver: state.keptLong(), Held: heldAside(work, state.Before)}))
}

// asideOf is what the last restore put aside, as it is kept by name.
func asideOf(work string, state restoredState) restoreAside {
	asides, _ := readRestoreAsides(work)
	if at := slices.IndexFunc(asides, func(aside restoreAside) bool { return aside.Folder == state.Before }); at >= 0 {
		return asides[at]
	}
	return restoreAside{Folder: state.Before, At: state.RestoredAt, TookOver: state.keptLong()}
}

// keepUndone keeps the data an undone takeover left, all that changed since it
// took over, as the data the takeover put aside was kept, and what any undone
// restore left with a legal hold in force in it.
func keepUndone(work, folder string, now time.Time, tookOver, held bool) error {
	restoreAsidesMu.Lock()
	defer restoreAsidesMu.Unlock()
	asides, known := readRestoreAsides(work)
	if _, err := os.Lstat(filepath.Join(work, folder)); err != nil || !known ||
		slices.ContainsFunc(asides, func(aside restoreAside) bool { return aside.Folder == folder }) {
		// dropped read: one that isn't there leaves nothing to keep, and one in no record stays while the record doesn't read
		return nil
	}
	return writeRestoreFile(work, restoreAsidesName, append(asides, restoreAside{Folder: folder, At: now.UnixMilli(), TookOver: tookOver, Held: held}))
}

// staysAside is whether a folder of the work is kept whatever comes after it.
func staysAside(work, folder string, now time.Time) bool {
	asides, known := readRestoreAsides(work)
	return !known || slices.ContainsFunc(asides, func(aside restoreAside) bool {
		return aside.Folder == folder && (aside.Held || aside.TookOver && now.Before(aside.until()))
	})
}

// expireRestoreAsides lets go of what a takeover put aside once it was kept
// for its time, while the server runs as well as at its start.
func expireRestoreAsides(work string, now time.Time) error {
	restoreAsidesMu.Lock()
	defer restoreAsidesMu.Unlock()
	if _, err := os.Lstat(filepath.Join(work, restorePendingName)); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	asides, _ := readRestoreAsides(work)
	for _, aside := range asides {
		if aside.TookOver && !aside.Held && !now.Before(aside.until()) {
			if err := dropRestoreFolder(filepath.Join(work, aside.Folder)); err != nil {
				return err
			}
		}
	}
	return nil
}

// dropRestoreAsides lets go of the data kept aside, as a reset does, but what
// was put aside under a legal hold.
func dropRestoreAsides(work string) error {
	restoreAsidesMu.Lock()
	defer restoreAsidesMu.Unlock()
	asides, _ := readRestoreAsides(work)
	for _, aside := range asides {
		if aside.Held {
			continue
		}
		if err := dropRestoreFolder(filepath.Join(work, aside.Folder)); err != nil {
			return err
		}
	}
	return nil
}

// measureRestoreAsides goes through the data kept aside for how much it holds,
// once each.
func measureRestoreAsides(ctx context.Context, app core.App) {
	work := restoreWorkDir(app.DataDir())
	asides, _ := readRestoreAsides(work)
	for _, aside := range asides {
		if aside.Bytes > 0 {
			continue
		}
		bytes, err := restoreFolderBytes(ctx, app.DataDir(), filepath.Join(work, aside.Folder))
		if err != nil || bytes == 0 { // dropped read: unread, the screen says no size
			continue
		}
		restoreAsidesMu.Lock()
		if now, known := readRestoreAsides(work); known {
			for i := range now {
				if now[i].Folder == aside.Folder {
					now[i].Bytes = bytes
				}
			}
			if err := writeRestoreFile(work, restoreAsidesName, now); err != nil {
				app.Logger().Warn("leafen restore: how much the data kept aside holds couldn't be kept", "error", err)
			}
		}
		restoreAsidesMu.Unlock()
	}
}

// restoreFolderBytes is how much a folder of the work holds, its part on the
// large files' disk with it.
func restoreFolderBytes(ctx context.Context, dataDir, folder string) (int64, error) {
	total := int64(0)
	for _, root := range []string{folder, storagePart(dataDir, folder)} {
		if root == "" {
			continue
		}
		if err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
			if err == nil {
				err = ctx.Err()
			}
			if err != nil || !entry.Type().IsRegular() {
				return err
			}
			info, err := entry.Info()
			if err == nil {
				total += info.Size()
			}
			return err
		}); err != nil {
			return 0, err
		}
	}
	return total, nil
}

// asideUntil is until when the data the last restore put aside is there, and
// whether the next scheduled backup is what ends it.
func asideUntil(aside restoreAside, schedule storedScheduledBackup) (until time.Time, backup bool) {
	until = aside.until()
	if next := time.UnixMilli(schedule.NextRunAt); !aside.TookOver && !aside.Held && schedule.Enabled && schedule.NextRunAt > 0 && next.Before(until) {
		return next, true
	}
	return until, false
}

// projectRestoreAsides is the data kept aside as the screen shows it, newest
// first.
func projectRestoreAsides(app core.App, schedule storedScheduledBackup) []administratorRestoreAside {
	asides, _ := readRestoreAsides(restoreWorkDir(app.DataDir()))
	projected := []administratorRestoreAside{}
	for _, aside := range slices.Backward(asides) {
		until, backup := asideUntil(aside, schedule)
		projected = append(projected, administratorRestoreAside{Folder: aside.Folder, At: time.UnixMilli(aside.At).UTC().Format(time.RFC3339),
			Until: until.UTC().Format(time.RFC3339), UntilBackup: backup, Bytes: aside.Bytes, TookOver: aside.TookOver, LegalHold: aside.Held})
	}
	return append(projected, projectHeldServiceAsides(app)...)
}

// deleteRestoreAside lets go of data kept aside before its time, for its room.
func deleteRestoreAside(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	work, folder := restoreWorkDir(event.App.DataDir()), event.Request.PathValue("folder")
	pending, _, err := readRestoreStatus(event.App.DataDir())
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't read the restore state.", err)
	}
	if pending != nil {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupRestorePending, "A restore waits for the server to start again.")
	}
	asides, _ := readRestoreAsides(work)
	at := slices.IndexFunc(asides, func(aside restoreAside) bool { return aside.Folder == folder })
	ofService := at < 0 && slices.ContainsFunc(heldServiceAsides(event.Request.Context(), event.App.DataDir()),
		func(aside heldServiceAside) bool { return filepath.Base(aside.folder) == folder })
	if at < 0 && !ofService {
		return apiError(event, http.StatusNotFound, errorCodeScheduledBackupUndoUnavailable, "That data is no longer kept.")
	}
	if ofService || asides[at].Held {
		if refused, err := refuseWhileServerHeld(event, "Deleting this data would erase", false); refused {
			return err
		}
	}
	// A key's call asks its person once the data is there (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	restoreAsidesMu.Lock()
	if ofService {
		_, err = deleteHeldServiceAside(event.Request.Context(), event.App.DataDir(), folder)
	} else {
		err = dropRestoreFolder(filepath.Join(work, folder))
	}
	restoreAsidesMu.Unlock()
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeScheduledBackupRestoreFailed, "Couldn't delete the data kept aside.", err)
	}
	return answerSchedule(event)
}
