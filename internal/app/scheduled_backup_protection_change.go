package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Changing what opens the backups (scheduled_backup_protection.go) without a
// moment in which what its person holds opens nothing. The server's row says
// what opens them and the keys kept at their place do open them, and a stop
// between the two — the server going off, the place not answering, its disk
// full — leaves them apart. So the place first takes the new way beside the
// one it replaces, then the row changes, and only then does the place let the
// old one go: stopped anywhere, the old way or the new one opens every backup
// there, and the next backup finishes it. A place that doesn't take the new
// way changes nothing, and whoever asked hears so.
//
// The first way there is waits for no place: nothing there is sealed yet, and
// the next backup, the first one sealed, brings its keys.

// backupProtectionPlaceWait is how long a change waits for the place.
var backupProtectionPlaceWait = 45 * time.Second

// errBackupCodeSuperseded is a recovery code shown before another was kept or
// the one there was dropped.
var errBackupCodeSuperseded = errors.New("the backups' recovery code changed since this one was shown")

// errBackupPlaceKeptOld is a place that didn't take a new way to open its
// backups: the ways before go on opening them.
type errBackupPlaceKeptOld struct{ error }

func (kept errBackupPlaceKeptOld) Unwrap() error { return kept.error }

type backupProtectionChange struct {
	// By is the way changed and Given its code or password; "" drops it.
	By, Given string
	// Beside leaves the codes there are opening the backups with the new one.
	Beside bool
	// Replaces, where it is said, is the codes the new one was shown
	// against (backupCodesHeld): others by now, and it changes nothing.
	Replaces *string
	// Moves is a save that sends the backups elsewhere.
	Moves bool
}

// changeBackupProtection changes what opens the server's backups, at their
// place and in its row.
func changeBackupProtection(ctx context.Context, app core.App, change backupProtectionChange) error {
	backupProtectionMu.Lock()
	defer backupProtectionMu.Unlock()
	stored, err := loadScheduledBackup(app)
	if err != nil {
		return err
	}
	return changeBackupKey(ctx, app, stored, change, func(wrapped scheduledBackupKeyWrapped) error {
		return saveScheduledBackupKey(app, wrapped)
	})
}

// changeBackupKey is changeBackupProtection on the row as read, under its
// lock, with save writing it.
func changeBackupKey(ctx context.Context, app core.App, stored storedScheduledBackup, change backupProtectionChange,
	save func(scheduledBackupKeyWrapped) error) error {
	// A person who said they kept a code is heard with their screen closed too.
	ctx = context.WithoutCancel(ctx)
	secret, err := scheduledBackupSecretOf(app, stored)
	if err != nil {
		return err
	}
	// Another server's backups, only read here so far: what opens them is
	// that server's to change until a person chooses to write there.
	if secret.Opened && !change.Moves {
		return errScheduledBackupPlaceOpened
	}
	atPlace, behind := secret.Record != nil && stored.targetSet() && !change.Moves, false
	if atPlace {
		newer, err := newerBackupKeyRecordAtPlace(ctx, app, stored, *secret.Record)
		if err != nil && change.Given != "" {
			return errBackupPlaceKeptOld{err}
		}
		if newer != nil {
			stored.KeyRecord, behind = string(mustJSON(newer)), true
		}
	}
	if change.Replaces != nil && *change.Replaces != backupCodesHeld(stored) {
		// The same code said to be kept twice at once is kept by the first of
		// them: it opens the backups, and whoever hears that it doesn't
		// throws away the one that does.
		if kept := backupCodeAlone(app, stored, change.Given); kept || behind {
			settleBackupKeyRecordAsLocked(ctx, app)
			if kept {
				return nil
			}
		}
		return errBackupCodeSuperseded
	}
	before := stored.KeyRecord
	wrapped, err := wrappedScheduledBackupKey(app, stored, change)
	if err != nil {
		if behind {
			settleBackupKeyRecordAsLocked(ctx, app)
		}
		return err
	}
	if atPlace && change.Given != "" {
		if err := putBackupKeyRecordAtPlace(ctx, app, stored, wrapped.Both); err != nil {
			return errBackupPlaceKeptOld{err}
		}
	}
	if err := save(wrapped); err != nil {
		if atPlace && change.Given != "" {
			putBackupKeyRecordBack(ctx, app, stored, before)
		}
		return err
	}
	publishBackupKeyRecord(ctx, app)
	return nil
}

// putBackupKeyRecordBack takes a way the server's row didn't take from the
// place again; the next backup does where this can't.
func putBackupKeyRecordBack(ctx context.Context, app core.App, stored storedScheduledBackup, before string) {
	record := scheduledBackupKeyRecord{}
	err := json.Unmarshal([]byte(before), &record)
	if err == nil {
		err = putBackupKeyRecordAtPlace(ctx, app, stored, record)
	}
	if err != nil {
		app.Logger().Warn("backup protection: the backup place lets a key record not saved go with its next backup", "error", err)
	}
}

// atBackupPlace does something at the backups' place within
// backupProtectionPlaceWait. A folder that answers nothing is left to itself
// after that.
func atBackupPlace(ctx context.Context, app core.App, stored storedScheduledBackup, do func(context.Context, scheduledBackupStore) error) error {
	ctx, cancel := context.WithTimeout(ctx, backupProtectionPlaceWait)
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		// A defect in it is its failure (panic_guard.go).
		ended <- guardedError(app, "backup protection at its place", func() error {
			store, err := openScheduledBackupStore(ctx, app, stored)
			if err != nil {
				return err
			}
			defer closeScheduledBackupStore(store)
			return do(ctx, store)
		})
	}()
	select {
	case err := <-ended:
		if err == nil || ctx.Err() == nil {
			return err
		}
	case <-ctx.Done():
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	return backupPlaceStalled{backupProtectionPlaceWait}
}

func putBackupKeyRecordAtPlace(ctx context.Context, app core.App, stored storedScheduledBackup, record scheduledBackupKeyRecord) error {
	return atBackupPlace(ctx, app, stored, func(ctx context.Context, store scheduledBackupStore) error {
		return putBackupKeyRecordIn(ctx, store, stored, record)
	})
}

func putBackupKeyRecordIn(ctx context.Context, store scheduledBackupStore, stored storedScheduledBackup, record scheduledBackupKeyRecord) error {
	if backupPlaceHeldSnapshots(stored, store) {
		if _, err := store.Stat(scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupSnapshotsName)); err != nil {
			return err
		}
	}
	if err := store.MakeDir(scheduledBackupRootName); err != nil {
		return err
	}
	return keepScheduledBackupKeyRecord(ctx, store, scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupKeysName), record)
}

// backupPlaceHeldSnapshots is whether the place is to have the snapshots of a
// backup that went well, looked for before its keys are written: a mount
// point its disk isn't on takes what is written and keeps it from them. A
// place not backed up to since it was chosen has none yet, and storage
// reached by an address alone never stands empty in its own place.
func backupPlaceHeldSnapshots(stored storedScheduledBackup, store scheduledBackupStore) bool {
	if _, inBucket := scheduledBackupStoreUnder(store).(*s3BackupStore); inBucket || stored.LastSuccessAt == 0 || stored.NextRunAt == 0 {
		return false
	}
	switch stored.LastErrorCode {
	case "", errorCodeScheduledBackupPlaceMissing, errorCodeScheduledBackupPlaceUnreachable, errorCodeScheduledBackupFolderUnavailable:
		return true
	}
	return false
}

// newerBackupKeyRecordAtPlace is the record the place holds of the server's
// key where it is newer than the server's own, or nil: a server brought back
// from a backup made before its recovery code changed has the earlier one.
func newerBackupKeyRecordAtPlace(ctx context.Context, app core.App, stored storedScheduledBackup, own scheduledBackupKeyRecord) (*scheduledBackupKeyRecord, error) {
	var newer *scheduledBackupKeyRecord
	err := atBackupPlace(ctx, app, stored, func(ctx context.Context, store scheduledBackupStore) error {
		if err := mendScheduledBackupKeys(ctx, app, store, scheduledBackupRootName); err != nil {
			return err
		}
		found, err := newerBackupKeyRecord(store, own)
		newer = found
		return err
	})
	if err != nil {
		return nil, err
	}
	return newer, nil
}

func newerBackupKeyRecord(store scheduledBackupStore, own scheduledBackupKeyRecord) (*scheduledBackupKeyRecord, error) {
	records, err := readScheduledBackupKeyRecords(store, scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupKeysName))
	if err != nil {
		return nil, err
	}
	at := scheduledBackupKeyRecordOf(records, own.ID)
	if at < 0 || records[at].Changed <= own.Changed || records[at].Check != own.Check || len(records[at].Wraps) == 0 {
		return nil, nil
	}
	return &records[at], nil
}

// settleBackupKeyRecord has the server's row and its backups' place say the
// same of what opens them, whichever of them is the newer: a backup or a
// replica that begins puts its key there as it read it, and a change made
// meanwhile, or one stopped midway before, is finished here, and the copy a
// stopped one left beside the keys goes.
func settleBackupKeyRecord(ctx context.Context, app core.App) {
	backupProtectionMu.Lock()
	defer backupProtectionMu.Unlock()
	settleBackupKeyRecordAsLocked(ctx, app)
}

// settleBackupKeyRecordAsLocked is settleBackupKeyRecord under the lock its
// caller holds. A change refused for what the place holds newer than the
// server's row settles them too: a server brought back from an earlier
// backup would refuse every new code until its next backup, each shown
// against codes that no longer open anything.
func settleBackupKeyRecordAsLocked(ctx context.Context, app core.App) {
	if err := settleBackupKeyRecordLocked(ctx, app); err != nil && ctx.Err() == nil {
		app.Logger().Warn("backup protection: the server's key record and its backup place's are settled with the next backup", "error", err)
	}
}

func settleBackupKeyRecordLocked(ctx context.Context, app core.App) error {
	stored, err := loadScheduledBackup(app)
	if err != nil || stored.SetByEnvironment || !stored.targetSet() || backupKeyOpened(stored) {
		return err
	}
	secret, err := scheduledBackupSecretOf(app, stored)
	if err != nil || secret.Record == nil {
		return err
	}
	var newer *scheduledBackupKeyRecord
	err = atBackupPlace(ctx, app, stored, func(ctx context.Context, store scheduledBackupStore) error {
		found, err := newerBackupKeyRecord(store, *secret.Record)
		if err != nil || found != nil {
			newer = found
			return err
		}
		if err := putBackupKeyRecordIn(ctx, store, stored, *secret.Record); err != nil {
			return err
		}
		_ = store.RemoveAll(scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupKeysName) + scheduledBackupKeysAside)
		return nil
	})
	if err != nil || newer == nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[backup_key_record]] = {:record}, [[revision]] = [[revision]] + 1
		WHERE [[id]] = 'default' AND [[backup_key_record]] = {:own}`).
		Bind(dbx.Params{"record": string(mustJSON(newer)), "own": stored.KeyRecord}).Execute()
	return err
}

// backupCodesHeld names the recovery codes that open the server's backups
// now, without what opens them: "" for none.
func backupCodesHeld(stored storedScheduledBackup) string {
	held := []string{}
	for _, wrap := range backupKeyWraps(stored) {
		if wrap.By == scheduledBackupWrapCode {
			held = append(held, wrap.Salt)
		}
	}
	return strings.Join(held, " ")
}

func backupKeyWraps(stored storedScheduledBackup) []scheduledBackupKeyWrap {
	record := scheduledBackupKeyRecord{}
	if stored.KeyRecord == "" || json.Unmarshal([]byte(stored.KeyRecord), &record) != nil {
		return nil
	}
	return record.Wraps
}
