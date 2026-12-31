package app

import (
	"context"
	"errors"
	"time"
)

// A backup's place that goes away while a run is under way and comes back: a
// share or a disk unmounted and mounted again, a server that starts again. A
// folder's mount point is left empty meanwhile and takes what is written, so
// contents copied in that moment weren't where the snapshot was; named in its
// list all the same, they left a backup that was said to have gone well and
// didn't restore. So a content just copied is looked for beside the snapshot
// it is for, and a run whose place went goes on once it is back: what it
// copied is there, and only the rest is copied. It fails as it did where the
// place stays away, and is tried again an hour on.

// scheduledBackupPlaceBack is how long a run waits for its place before each
// time it goes on.
var scheduledBackupPlaceBack = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

// errBackupPlaceWent is a run's failure for its place, which had taken the
// first of its snapshot.
type errBackupPlaceWent struct{ error }

func (went errBackupPlaceWent) Unwrap() error { return went.error }

// backupPlaceWentMidway says of a failure met past a snapshot's beginning
// whether it is that its place went.
func backupPlaceWentMidway(err error) error {
	if err == nil || storedFilesAway(err) || placeSilent(err) || errors.Is(err, context.Canceled) {
		return err
	}
	switch scheduledBackupErrorCode(err) {
	case errorCodeScheduledBackupPlaceMissing, errorCodeScheduledBackupPlaceUnreachable:
		return errBackupPlaceWent{err}
	}
	return err
}

// scheduledBackupHeldBeside looks for a content just copied, and for the
// snapshot being written beside it: the snapshot first, so a place that comes
// back between the two shows it and not what went into the empty folder.
// Storage reached by an address alone never stands empty in its own place.
func scheduledBackupHeldBeside(store scheduledBackupStore, snapshot string) func(string) error {
	if _, inBucket := scheduledBackupStoreUnder(store).(*s3BackupStore); inBucket {
		return func(string) error { return nil }
	}
	return func(content string) error {
		for _, path := range []string{snapshot, content} {
			if _, err := store.Stat(path); err != nil {
				return err
			}
		}
		return nil
	}
}

// backupPlaceGone is why a place that holds none of Leafen's backups isn't
// there itself — its folder moved, its disk taken out or its share not
// mounted, a WebDAV server with no folder at its address — or can't be asked:
// what a run finds before it writes there (folderBackupStore.MakeDir). Nil
// where the place is there and holds none. Storage says of a bucket that
// isn't there as it lists it, and nothing under an address in one that is
// there is only none.
func backupPlaceGone(store scheduledBackupStore) error {
	if _, inBucket := scheduledBackupStoreUnder(store).(*s3BackupStore); inBucket {
		return nil
	}
	// A folder's place is asked as a run asks it, by its whole path.
	if folder, isFolder := scheduledBackupStoreUnder(store).(folderBackupStore); isFolder {
		return folder.placeThere()
	}
	_, err := store.Stat("")
	return err
}

// scheduledBackupStoreUnder is the place itself under what watches or counts
// what it is asked.
func scheduledBackupStoreUnder(store scheduledBackupStore) scheduledBackupStore {
	for {
		switch over := store.(type) {
		case askedBackupStore:
			store = over.scheduledBackupStore
		case countingBackupStore:
			store = over.scheduledBackupStore
		case heardBackupStore:
			store = over.scheduledBackupStore
		default:
			return store
		}
	}
}

// writeSnapshotAgain writes a run's snapshot, going on a few times in a place
// that went away as it was written.
func (runner *scheduledBackupRunner) writeSnapshotAgain(ctx context.Context, schedule storedScheduledBackup, secret scheduledBackupSecret,
	now time.Time, progress *backupProgress) (scheduledBackupOutcome, error) {
	outcome, err := runner.writeSnapshot(ctx, schedule, secret, now)
	if !errors.As(err, &errBackupPlaceWent{}) {
		return outcome, err
	}
	for again, wait := range scheduledBackupPlaceBack {
		runner.app.Logger().Warn("scheduled backup: its place went as it was written; going on once it is back",
			"wait", wait.String(), "error", err)
		select {
		case <-ctx.Done():
			return outcome, ctx.Err()
		case <-time.After(wait):
		}
		progress.goesOn(again + 1)
		if outcome, err = runner.writeSnapshot(ctx, schedule, secret, now); err == nil || ctx.Err() != nil {
			return outcome, err
		}
		// Not back yet, it fails before it begins.
		if went := backupPlaceWentMidway(err); !errors.As(went, &errBackupPlaceWent{}) {
			return outcome, err
		}
	}
	return outcome, err
}

// goesOn has a run counted anew that goes on for the so manieth time.
func (progress *backupProgress) goesOn(again int) {
	progress.add(func(view *administratorBackupProgress) {
		*view = administratorBackupProgress{Kind: view.Kind, Step: backupProgressStepFiles, StartedAt: view.StartedAt,
			BytesSent: view.BytesSent, TriedAgain: again}
	})
}
