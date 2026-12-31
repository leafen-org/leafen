package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"

	"leafen.org/leafen/internal/tryapps"
)

// Restoring a folder backup from the app: the
// backup replaces what the server holds now, and what it held stays aside so
// the restore can be undone. The running server only puts the backup together
// and leaves a note; the next start, before the database opens, moves the
// current data aside and the restored data in. The work happens in the data
// folder's own backups folder: the same file system as the data, so every
// move is a rename even when the data folder is a mounted volume, and a place
// neither kind of backup takes; where that folder is on another disk, in one
// beside it (data_disk_work.go).
const (
	restoreWorkDirName   = ".leafen-restore"
	restorePendingName   = "pending.json"
	restoreStateName     = "restored.json"
	restoreStagedName    = "staged"
	restoreBeforePrefix  = "before-"
	restoreUndonePrefix  = "undone-"
	restoreKindRestore   = "restore"
	restoreKindUndo      = "undo"
	restorePhaseReady    = "ready"
	restorePhaseMovingIn = "moving-in"
	// restorePhaseIn is data that is all in, whose history isn't marked yet (restored_history.go).
	restorePhaseIn = "in"
	// How long the data from before a restore stays to undo it, unless the
	// next scheduled backup succeeds first; a takeover's stays longer
	// (restore_kept_aside.go).
	restoreKeepFor = 7 * 24 * time.Hour
)

// restoreStaysPut is what belongs to this machine and stays through a
// restore: the folder the work is in where the backups folder is on another
// disk, its downloaded program, the desktop app's updates and window, its
// replica mark, or the note that its data moved elsewhere, the note of a
// move it took in (server_move.go), the lock the serving process holds
// (server_data_lock.go), which moved aside would let a second take a new
// one, the mark of a folder apps are tried in (try_apps.go), and the room
// kept on this disk (kept_room.go). The replica's working state goes aside.
var restoreStaysPut = []string{dataDiskWorkName, "bin", "updates", "desktop.json", "window-background", replicaHolderName, replicaFencedName, serverMovedInName,
	serverDataLockName, setupRestoreSignInName, tryapps.MarkName, keptRoomName}

var restoreFolderPattern = regexp.MustCompile(`^(staged|(before|undone)-[0-9]{13})$`)

// pendingRestore is the note a requested restore, or its undoing, leaves for
// the next start: which folder of the work becomes the data, and where the
// data held now goes.
type pendingRestore struct {
	Kind        string `json:"kind"`
	Phase       string `json:"phase"`
	Snapshot    string `json:"snapshot,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Source      string `json:"source"`
	Keep        string `json:"keep"`
	RequestedAt int64  `json:"requestedAt"`
	// RequestedBy is the administrator who asked for it from the screen,
	// whom its audit line names (server_audit_restore.go).
	RequestedBy string `json:"requestedBy,omitempty"`
	// FirstSetup is how one made in the server's first setup, before it had
	// an administrator, was asked for: firstSetupByScreen or firstSetupByAgent.
	FirstSetup string `json:"firstSetup,omitempty"`
	// Made is when the backup was made, as its list says (data_moment.go).
	Made string `json:"made,omitempty"`
	// Service is the service whose data alone a restore of its kind puts
	// back (backup_restore_service_screen.go), and ServiceFiles the folder in
	// the service's area its files were put together in, "" for none.
	Service      string `json:"service,omitempty"`
	ServiceFiles string `json:"serviceFiles,omitempty"`
	// TakesOver is a restore that takes the replica over: this server holds
	// the data again, so the note that its data moved goes with it.
	TakesOver bool `json:"takesOver,omitzero"`
	// Handed is a takeover by a server that had handed all of its own over
	// before, or had nothing: what it puts aside is nobody's only copy
	// (nothingAlone).
	Handed bool `json:"handed,omitzero"`
	// GoesOn is how the data goes on from the primary's, a standby's takeover
	// (data_goes_on.go); nil for one with too much missing to say so.
	GoesOn *dataGoesOn `json:"goesOn,omitempty"`
	// KeepsUndone has an undoing keep the data it takes out, that of a server
	// that took another's over up to a month ago (restore_kept_aside.go).
	KeepsUndone bool `json:"keepsUndone,omitzero"`
	// Without is what a replica's restore went without (replica_restore_lacks.go).
	Without *administratorReplicaLacks `json:"without,omitempty"`
	// filesSettled is data put together whose stored files the disk has
	// already (restoredFiles), for what leaves the note.
	filesSettled bool
	// Epoch is the one the data takes, noted as it is in (noteDataIn).
	Epoch string `json:"epoch,omitempty"`
	// PriorState is the record of the last restore before this one, kept once
	// this one's takes its place. A restore its start refused
	// (restore_start_refused.go) has it put back, and says why.
	PriorState json.RawMessage `json:"priorState,omitempty"`
	Refusal    string          `json:"refusal,omitempty"`
}

// restoredState is what the last restore left: when, from which snapshot,
// and the folder holding the data from before, while it is kept.
type restoredState struct {
	Snapshot   string `json:"snapshot"`
	RestoredAt int64  `json:"restoredAt"`
	Before     string `json:"before"`
	// Without is what it went without, a replica's restore.
	Without *administratorReplicaLacks `json:"without,omitempty"`
	// Handed is pendingRestore's.
	Handed bool `json:"handed,omitzero"`
}

// registerPendingRestore finishes a restore asked for before the server
// stopped, first of all, before anything opens the data. A server's start
// alone does, and lets go of what earlier ones kept (server_start_work.go).
func registerPendingRestore(pb *pocketbase.PocketBase) {
	pb.OnBootstrap().Bind(&hook.Handler[*core.BootstrapEvent]{
		Id:       "leafenPendingRestore",
		Priority: -1000,
		Func: func(event *core.BootstrapEvent) error {
			if !processServes(event.App) {
				if err := leaveUpdateToServer(event.App); err != nil {
					return err
				}
				return event.Next()
			}
			release, err := beginStartWork(event.App)
			if err != nil {
				return err
			}
			now := time.Now()
			// A service's data put back alone comes in before anything opens it (backup_restore_service_screen.go).
			followServiceRestore(event.App, now)
			if err := takeUpUnmarkedRestore(event.App.DataDir()); err != nil {
				event.App.Logger().Warn("leafen restore: whether the last restore was cut off couldn't be read", "error", err)
			}
			applied, err := applyPendingRestore(event.App.DataDir(), now)
			// The note stays until the data's history is marked.
			before := readRestoreBeforeStart(event.App.DataDir())
			release()
			if err != nil {
				return fmt.Errorf("finishing the restore asked for before the server stopped: %w", err)
			}
			restoredDataOpening.Store(applied)
			err = event.Next()
			restoredDataOpening.Store(false)
			if restoreRefusedByStart(applied, err) {
				// The start refused what came in: the data held before
				// comes back, and the start begins again with it, from the
				// first step — a hook's chain runs once (restore_start_refused.go).
				if putErr := putBackRefusedRestore(event.App, before, err, now); putErr != nil {
					return errors.Join(err, putErr)
				}
				return event.App.Bootstrap()
			} else if err != nil {
				return startCouldntOpen(event.App.DataDir(), err)
			}
			auditServiceRestores(event.App)
			if err := settleRestoredHistory(event.App, applied, before, now); err != nil {
				return fmt.Errorf("marking the restored data's new history: %w", err)
			}
			// Last, once the data's new history is marked: what only a
			// refusal would have put back goes.
			if err := finishAppliedRestore(event.App.DataDir(), before); err != nil {
				event.App.Logger().Warn("leafen restore: the data an undone restore or a reset held couldn't be let go of", "error", err)
			}
			return nil
		},
	})
}

func restoreWorkDir(dataDir string) string {
	return filepath.Join(dataDiskWorkFolder(dataDir), restoreWorkDirName)
}

// restoreWorkDataDir is the data folder a restore's work folder is in.
func restoreWorkDataDir(work string) string {
	return filepath.Dir(filepath.Dir(work))
}

func readRestoreFile(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

// writeRestoreFile writes a note whole or not at all: a file beside it,
// synced, then renamed over it.
func writeRestoreFile(work, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeFileDurably(work, name, raw)
}

// writeFileDurably writes a file whole or not at all: a partial file synced,
// then renamed over it, and the folder synced.
func writeFileDurably(work, name string, raw []byte) error {
	if err := os.MkdirAll(work, 0o700); err != nil {
		return err
	}
	partial := filepath.Join(work, "."+name+".partial")
	file, err := os.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Rename(partial, filepath.Join(work, name)); err != nil {
		return err
	}
	return syncPath(work)
}

// applyPendingRestore finishes a restore, or its undoing, that a running
// server asked for: before the database opens it moves the data held now
// into the work folder and the chosen folder's data into its place. Each
// step is a rename, and the note says which step comes next, so a start cut
// off partway finishes on the next one. With nothing asked for it lets go of
// data from before a restore once it is no longer kept.
func applyPendingRestore(dataDir string, now time.Time) (bool, error) {
	work := restoreWorkDir(dataDir)
	pending := pendingRestore{}
	if err := readRestoreFile(filepath.Join(work, restorePendingName), &pending); errors.Is(err, fs.ErrNotExist) {
		if restoreKeepWaits(dataDir) {
			return false, nil
		}
		return false, expireRestoreKeep(work, now)
	} else if err != nil {
		return false, fmt.Errorf("the restore note can't be read: %w", err)
	}
	// A service's note is followed apart, and the rest of the data stays (applyPendingServiceRestore).
	if pending.Kind == restoreKindService {
		return false, nil
	}
	if (pending.Kind != restoreKindRestore && pending.Kind != restoreKindUndo && pending.Kind != restoreKindReset) ||
		!(restoreFolderPattern.MatchString(pending.Source) || restoreRefusedPattern.MatchString(pending.Source)) ||
		!restoreFolderPattern.MatchString(pending.Keep) ||
		pending.Source == pending.Keep {
		return false, errors.New("the restore note names folders it can't")
	}
	source, keep := filepath.Join(work, pending.Source), filepath.Join(work, pending.Keep)
	// What the restore before this one put aside goes on being kept by name (restore_kept_aside.go).
	if err := noteRestoreAside(work); err != nil {
		return false, err
	}
	// A note over data that isn't all there moves nothing, or puts back
	// what it moved (restore_pending_broken.go).
	if broken, err := settleBrokenRestore(dataDir, work, pending, now); broken || err != nil {
		return false, err
	}
	if pending.Phase == restorePhaseReady {
		if err := os.MkdirAll(keep, 0o700); err != nil {
			return false, err
		}
		// Everything but the backups folder, which holds this work and
		// the server's own backups, and what belongs to this machine,
		// moves aside; a reset moves its own part (server_reset_start.go).
		// What another program holds is waited for (held_files.go).
		left, err := restoreLeftInPlace(pending, dataDir)
		if err != nil {
			return false, err
		}
		if err := resetKeptBack(dataDir, keep, pending); err != nil {
			return false, giveUpRestore(work, pending, err, now)
		}
		// What comes in fits the disks as they are now, or nothing goes aside (restore_storage_disk.go).
		if pending.Kind != restoreKindReset {
			if err := requireStoragePart(dataDir, source); err != nil {
				return false, giveUpRestore(work, pending, err, now)
			}
			if err := keepWhatStays(dataDir, source, pending); err != nil {
				return false, giveUpRestore(work, pending, err, now)
			}
		}
		began := time.Now()
		err = moveDataAside(dataDir, keep, left...)
		// A wait for what was held is past: the screen says when it went in, or didn't.
		now = now.Add(time.Since(began).Truncate(time.Second))
		if err != nil {
			return false, giveUpRestore(work, pending, fmt.Errorf("moving the current data aside: %w", err), now)
		}
		if err := errors.Join(syncPath(keep), syncPath(dataDir)); err != nil {
			return false, err
		}
		pending.Phase = restorePhaseMovingIn
		if err := writeRestoreFile(work, restorePendingName, pending); err != nil {
			return false, err
		}
	}
	if pending.Phase != restorePhaseMovingIn && pending.Phase != restorePhaseIn {
		return false, errors.New("the restore note names a step it can't")
	}
	// A reset brings nothing in: its data starts afresh, and the start carries
	// what it keeps over (carryOverServerReset).
	if pending.Kind == restoreKindReset {
		if pending.Phase == restorePhaseIn {
			return true, nil
		}
		if err := errors.Join(clearServerResetLeftovers(dataDir), dropRestoreFolder(source), syncPath(dataDir)); err != nil {
			return false, err
		}
		return true, nil
	}
	// An older snapshot may hold some of what stays put: this machine's
	// own wins.
	for _, name := range restoreStaysPut {
		if err := os.RemoveAll(filepath.Join(source, name)); err != nil {
			return false, err
		}
	}
	// A start cut off once the source was all moved in and taken away
	// finds nothing left to move.
	_, err := os.Stat(source)
	sourceLeft := !errors.Is(err, fs.ErrNotExist)
	if sourceLeft {
		if err := moveDataIn(dataDir, source, core.LocalBackupsDirName); err != nil {
			return false, fmt.Errorf("moving the restored data in: %w", err)
		}
	}
	// 2026-11-03 audit: an old primary that took the replica back kept the
	// note, and with its standby fenced too, neither server took changes.
	if pending.TakesOver {
		if err := os.Remove(filepath.Join(dataDir, replicaFencedName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	if err := syncPath(dataDir); err != nil {
		return false, err
	}
	if sourceLeft {
		if err := syncPath(source); err != nil {
			return false, err
		}
	}
	if pending.Phase == restorePhaseMovingIn {
		if err := noteDataIn(work, pending); err != nil {
			return false, err
		}
	}
	// From here on nothing says where the data stood before but the note.
	if pending.Kind == restoreKindRestore {
		if err := writeRestoreFile(work, restoreStateName, restoredState{
			Snapshot: pending.Snapshot, RestoredAt: now.UnixMilli(), Before: pending.Keep, Without: pending.Without, Handed: pending.Handed,
		}); err != nil {
			return false, err
		}
	} else {
		// Undone: the data from before is back, and the restored data goes
		// once the start went through (finishAppliedRestore); cut off before,
		// the next start lets go of it as of any folder no note names.
		if err := os.Remove(filepath.Join(work, restoreStateName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
	}
	if err := os.Remove(source); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := noteRestoreAside(work); err != nil {
		return false, err
	}
	// Done, the word of an earlier one that couldn't finish goes, with the
	// data a start refused then.
	if err := forgetRestoreFailure(work); err != nil {
		return false, err
	}
	return true, syncPath(work)
}

// settleScheduledBackupAfterRestore keeps the next backup at its time: the
// restored data's schedule was read when its snapshot was taken, partway
// through that backup, and would back up at once — which would let go of
// the data from before the restore right away. Its record of failed runs
// starts anew too, however the data was restored or undone: the count, the
// day's mails (the backups' and the replica's) and the last failure's reason
// it holds were the runs before that backup — one that worked, for a
// snapshot — so the restored data's own next runs tell whether backups fail
// (2026-11-21: a snapshot made right after two failed runs came back with
// the band saying they kept failing). A backup refused for want of
// protection is no run and stays, as it is. A replica taken over — a standby,
// or a server restored from the continuous replica — holds the primary's data
// as it was a moment before, not a snapshot partway through its backup: the
// next backup keeps the primary's time (2026-12-02: started anew from the
// takeover, the next one came about 11 hours later than the primary's).
func settleScheduledBackupAfterRestore(app core.App, now time.Time) {
	settleScheduledBackupAfter(app, now, false)
}

func settleScheduledBackupAfter(app core.App, now time.Time, tookOver bool) {
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[running_since]] = 0, [[run_requested]] = 0,
		[[next_run_at]] = CASE WHEN {:tookOver} AND [[next_run_at]] > 0 THEN [[next_run_at]]
			ELSE {:now} + [[interval_hours]] * 3600000 END, [[failure_count]] = 0, [[alerted_at]] = 0,
		[[replication_alerted_at]] = 0,
		[[last_error_code]] = CASE WHEN [[last_error_code]] = {:refused} THEN [[last_error_code]] ELSE '' END
		WHERE [[id]] = 'default'`).
		Bind(dbx.Params{"now": now.UnixMilli(), "refused": errorCodeBackupProtectionRequired, "tookOver": tookOver}).Execute(); err != nil {
		logDurableJobDiagnostic(app, errorCodeScheduledBackupRestoreFailed, newDiagnosticReference(), "",
			"scheduled-backup", "restore-settle", err)
	}
}

// expireRestoreKeep lets go of the data from before a restore once it has
// been kept long enough, and of any folder an earlier restore left.
func expireRestoreKeep(work string, now time.Time) error {
	if err := errors.Join(expireRestoreFailure(work, now), noteRestoreAside(work), expireRestoreAsides(work, now)); err != nil {
		return err
	}
	state := restoredState{}
	err := readRestoreFile(filepath.Join(work, restoreStateName), &state)
	if errors.Is(err, fs.ErrNotExist) {
		return removeRestoreLeftovers(work, "")
	}
	if err != nil {
		return err
	}
	if state.Before != "" && !state.keptLong() && !asideOf(work, state).Held && now.Sub(time.UnixMilli(state.RestoredAt)) > restoreKeepFor {
		return releaseRestoreKeep(work, state)
	}
	return removeRestoreLeftovers(work, state.Before)
}

// releaseRestoreKeep removes the data from before a restore; the restore can
// no longer be undone.
func releaseRestoreKeep(work string, state restoredState) error {
	if state.Before == "" {
		return nil
	}
	if !restoreFolderPattern.MatchString(state.Before) {
		return errors.New("the restore record names a folder it can't")
	}
	if err := dropRestoreFolder(filepath.Join(work, state.Before)); err != nil {
		return err
	}
	state.Before = ""
	if err := writeRestoreFile(work, restoreStateName, state); err != nil {
		return err
	}
	return removeRestoreLeftovers(work, "")
}

// removeRestoreLeftovers removes the work's folders no note names: a
// restore put together and never asked for, or data a restore left behind.
func removeRestoreLeftovers(work, kept string) error {
	entries, err := os.ReadDir(work)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || name == kept || !restoreFolderPattern.MatchString(name) || staysAside(work, name, time.Now()) {
			continue
		}
		if err := dropRestoreFolder(filepath.Join(work, name)); err != nil {
			return err
		}
	}
	return dropLoneStorageParts(restoreWorkDataDir(work))
}

// readRestoreStatus is what the screen shows of restores: one waiting for
// the next start, and the last one with how long it can be undone.
func readRestoreStatus(dataDir string) (pending *pendingRestore, state *restoredState, err error) {
	work := restoreWorkDir(dataDir)
	waiting := pendingRestore{}
	if err := readRestoreFile(filepath.Join(work, restorePendingName), &waiting); err == nil {
		pending = &waiting
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	last := restoredState{}
	if err := readRestoreFile(filepath.Join(work, restoreStateName), &last); err == nil {
		if last.Before != "" {
			if _, statErr := os.Stat(filepath.Join(work, last.Before)); statErr != nil {
				last.Before = ""
			}
		}
		state = &last
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	return pending, state, nil
}

func restoreStamp(now time.Time) string {
	return fmt.Sprintf("%013d", now.UnixMilli())
}

func restoreSnapshotNameValid(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && filepath.Base(name) == name &&
		!strings.ContainsAny(name, `/\`) && len(name) <= 255
}
