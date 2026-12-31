package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Keys kept beside the backups that don't read as keys. A version before the
// keys were written beside themselves first (scheduled_backup_key_records.go)
// left a file cut short where the connection went as it wrote, and a place
// with one took no more backups: not even a new recovery code put it right,
// until a person took the file away by hand.
//
// A server that keeps its backups there puts it right as it next writes: what
// is there is kept beside the keys under its own name, never written over or
// deleted, as it may hold another server's; the keys whole in it, before
// where it was cut, stay in force; and the server writes its own again. A
// server that has nothing there leaves the place as it is, as it does another
// server's: what the damaged keys open may be all a lost server left.

// scheduledBackupKeysDamagedAside comes after the keys' name, and the time.
const scheduledBackupKeysDamagedAside = ".damaged-"

const scheduledBackupKeysDamagedLayout = "20060102T150405Z"

// scheduledBackupKeysReadAgain is how long after a file that didn't read as
// keys it is read again: another server may be writing it just then.
var scheduledBackupKeysReadAgain = 3 * time.Second

// mendScheduledBackupKeys puts keys that don't read right again, at a place
// this server's own backups or replica are at.
func mendScheduledBackupKeys(ctx context.Context, app core.App, store scheduledBackupStore, root string) error {
	path := scheduledBackupStoreJoin(root, scheduledBackupKeysName)
	_, _, err := readScheduledBackupKeys(store, path)
	if !errors.Is(err, errBackupKeysDamaged) {
		return nil // whoever reads them next says what else is wrong
	}
	raw, err := damagedScheduledBackupKeys(ctx, store, path)
	if raw == nil || err != nil {
		return err
	}
	if ours, err := backupPlaceHoldsOwn(app, store, root); err != nil || !ours {
		return err // refused as it was, naming the damage
	}
	aside, err := keepDamagedBackupKeys(store, path, raw, time.Now())
	if err != nil {
		return err
	}
	// Another server that put them right meanwhile has: they are read anew.
	if held, err := scheduledBackupStoreReadAll(store, path); err != nil || !bytes.Equal(held, raw) {
		return err
	}
	whole := wholeScheduledBackupKeyRecords(raw)
	if err := writeScheduledBackupKeyRecords(store, path, whole); err != nil {
		return err
	}
	app.Logger().Warn("scheduled backup: the keys kept with the backups were damaged, so they were kept aside and written again",
		"aside", aside, "keysWhole", len(whole))
	return nil
}

// damagedScheduledBackupKeys is the file as two readings in a row gave it,
// nil once it reads as keys after all. One still changing, or not as long as
// its place says it is — an answer cut short on its way, a sign-in page a
// proxy gives in its stead — is its place's doing, tried again with the next
// run.
func damagedScheduledBackupKeys(ctx context.Context, store scheduledBackupStore, path string) ([]byte, error) {
	var before []byte
	for try := range 4 {
		if try > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(scheduledBackupKeysReadAgain):
			}
		}
		if _, _, err := readScheduledBackupKeys(store, path); !errors.Is(err, errBackupKeysDamaged) {
			return nil, err
		}
		raw, err := scheduledBackupStoreReadAll(store, path)
		if err != nil {
			return nil, err
		}
		if try > 0 && bytes.Equal(raw, before) {
			if entry, err := store.Stat(path); err != nil {
				return nil, err
			} else if entry.Size > 0 && entry.Size != int64(len(raw)) {
				return nil, backupPlaceReadError{err: fmt.Errorf("%s at the backup location is %d bytes, and %d came", path, entry.Size, len(raw))}
			}
			return raw, nil
		}
		before = raw
	}
	return nil, backupPlaceReadError{err: errors.New(path + " at the backup location kept changing as it was read")}
}

// keepDamagedBackupKeys keeps the file beside the keys, read back, and is
// its name.
func keepDamagedBackupKeys(store scheduledBackupStore, path string, raw []byte, now time.Time) (string, error) {
	name := path + scheduledBackupKeysDamagedAside + now.UTC().Format(scheduledBackupKeysDamagedLayout)
	if held, err := scheduledBackupStoreReadAll(store, name); err == nil && !bytes.Equal(held, raw) {
		return "", fmt.Errorf("%s is at the backup location already", name)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := store.Replace(name, raw); err != nil {
		return "", err
	}
	if held, err := scheduledBackupStoreReadAll(store, name); err != nil {
		return "", err
	} else if !bytes.Equal(held, raw) {
		return "", errBackupKeysDamaged
	}
	return name, nil
}

// wholeScheduledBackupKeyRecords are the records that read whole in a file
// that doesn't, up to where it was cut short.
func wholeScheduledBackupKeyRecords(raw []byte) []scheduledBackupKeyRecord {
	records, decoder := []scheduledBackupKeyRecord{}, json.NewDecoder(bytes.NewReader(raw))
	if opened, err := decoder.Token(); err != nil || opened != json.Delim('[') {
		return records
	}
	for decoder.More() {
		record := scheduledBackupKeyRecord{}
		if err := decoder.Decode(&record); err != nil || record.ID == "" || record.Check == "" {
			break
		}
		records = append(records, record)
	}
	return records
}

// readWholeScheduledBackupKeyRecords reads the records of keys that may be
// damaged, and the damage where they are: what opens a backup is tried on the
// ones that read whole before the damage is said, as a server lost since has
// no other way in.
func readWholeScheduledBackupKeyRecords(store scheduledBackupStore, path string) (records []scheduledBackupKeyRecord, damage, err error) {
	if records, err = readScheduledBackupKeyRecords(store, path); !errors.Is(err, errBackupKeysDamaged) {
		return records, nil, err
	}
	raw, readErr := scheduledBackupStoreReadAll(store, path)
	if readErr != nil {
		return nil, nil, readErr
	}
	return wholeScheduledBackupKeyRecords(raw), err, nil
}

// backupPlaceHoldsOwn is whether the place is one this server's backups or
// its replica are at, or holds no backups at all.
func backupPlaceHoldsOwn(app core.App, store scheduledBackupStore, root string) (bool, error) {
	names, err := wholeScheduledBackupSnapshotsListed(store, root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	ownership, err := scheduledBackupOwnershipOf(app, store, root)
	if err != nil {
		return false, err
	}
	parted := scheduledBackupSnapshotsOf(store, root, names, ownership, false)
	if len(parted.own) > 0 {
		return true, nil
	}
	owner, err := readReplicaOwner(store)
	if err != nil {
		return false, err
	}
	if owner != nil {
		holder, err := loadReplicaHolder(app.DataDir())
		return err == nil && owner.Holder == holder.Holder, err
	}
	return len(names) == 0, nil
}

// backupKeysKeptAsideSinceLast is the damaged keys kept at the place since
// this server's last backup, "" for none: the backup made after says so once,
// on every server that backs up there, each having written its own key again
// by then.
func backupKeysKeptAsideSinceLast(app core.App, store scheduledBackupStore, root string) string {
	// dropped read: words only; unread, the backup goes without them.
	stored, _ := loadScheduledBackup(app)
	if stored.LastSuccessAt == 0 {
		return ""
	}
	return backupKeysKeptAside(store, root, time.UnixMilli(stored.LastSuccessAt))
}

// backupKeysKeptAside is the newest of the damaged keys kept at the place
// since the time, "" for none.
func backupKeysKeptAside(store scheduledBackupStore, root string, since time.Time) string {
	entries, err := store.List(root)
	if err != nil {
		return ""
	}
	newest := ""
	for _, entry := range entries {
		at, found := strings.CutPrefix(entry.Name, scheduledBackupKeysName+scheduledBackupKeysDamagedAside)
		kept, err := time.Parse(scheduledBackupKeysDamagedLayout, at)
		if found && err == nil && !entry.Dir && kept.After(since) && entry.Name > newest {
			newest = entry.Name
		}
	}
	return newest
}
