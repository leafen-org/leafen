package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

// The keys kept beside the backups at their place (keys.json): what a
// recovery code or a password opens the backups with once this server is
// gone. So the file is never without a whole copy at its place, and an older
// record of a key never goes over a newer one.
//
// A record says when what wraps its key last changed. More than one holds a
// server's record: its database, a backup or a replica under way that read
// it as it began, its standby, and the same server brought back from an
// earlier backup. Whichever of them writes, the newest stays, or a recovery
// code its person was told to keep would open nothing, and the one they
// threw away would again.
//
// It is written beside itself first, read back, and only then over the one
// there: a WebDAV server may cut a file down before it finds its disk full or
// the connection gone, and with it every way into the backups. One found
// missing or damaged is read from the copy beside it.

// scheduledBackupKeysAside is the copy's name after the file's own.
const scheduledBackupKeysAside = ".next"

func readScheduledBackupKeyRecords(store scheduledBackupStore, path string) ([]scheduledBackupKeyRecord, error) {
	records, _, err := readScheduledBackupKeys(store, path)
	return records, err
}

// readScheduledBackupKeys reads a place's keys, and whether they are whole
// only in the copy beside them.
func readScheduledBackupKeys(store scheduledBackupStore, path string) (records []scheduledBackupKeyRecord, aside bool, err error) {
	records, err = readScheduledBackupKeysAt(store, path)
	if err == nil || !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errBackupKeysDamaged) {
		return records, false, err
	}
	if beside, besideErr := readScheduledBackupKeysAt(store, path+scheduledBackupKeysAside); besideErr == nil {
		return beside, true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return []scheduledBackupKeyRecord{}, false, err
}

func readScheduledBackupKeysAt(store scheduledBackupStore, path string) ([]scheduledBackupKeyRecord, error) {
	raw, err := scheduledBackupStoreReadAll(store, path)
	if err != nil {
		return nil, err
	}
	records := []scheduledBackupKeyRecord{}
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, errBackupKeysDamaged
	}
	return records, nil
}

// writeScheduledBackupKeyRecords writes a place's keys whole, never at more
// than would be read back.
func writeScheduledBackupKeyRecords(store scheduledBackupStore, path string, records []scheduledBackupKeyRecord) error {
	encoded, err := json.MarshalIndent(records, "", " ")
	if err != nil {
		return err
	}
	if len(encoded) > scheduledBackupRecordMost {
		return fmt.Errorf("%s at the backup location would be %w: it holds %d keys", path, errScheduledBackupRecordTooLong, len(records))
	}
	for _, name := range []string{path + scheduledBackupKeysAside, path} {
		if err := store.Replace(name, encoded); err != nil {
			return err
		}
		if held, err := scheduledBackupStoreReadAll(store, name); err != nil {
			return err
		} else if !bytes.Equal(held, encoded) {
			return errBackupKeysDamaged
		}
	}
	// The copy goes; one that stays goes with the next backup (settleBackupKeyRecord).
	_ = store.RemoveAll(path + scheduledBackupKeysAside)
	return nil
}

// scheduledBackupKeyRecordOf is the record of a key among a place's.
func scheduledBackupKeyRecordOf(records []scheduledBackupKeyRecord, id string) int {
	for at := len(records) - 1; at >= 0; at-- {
		if records[at].ID == id {
			return at
		}
	}
	return -1
}

// keepScheduledBackupKeyRecord has a place hold the record, unless it holds a
// newer one of the same key.
func keepScheduledBackupKeyRecord(ctx context.Context, store scheduledBackupStore, path string, record scheduledBackupKeyRecord) error {
	records, aside, err := readScheduledBackupKeys(store, path)
	if err != nil {
		return err
	}
	at := scheduledBackupKeyRecordOf(records, record.ID)
	switch {
	case at < 0:
		records = append(records, record)
	case records[at].Changed > record.Changed || bytes.Equal(mustJSON(records[at]), mustJSON(record)):
		if !aside {
			return nil
		}
	default:
		records[at] = record
	}
	// Given up meanwhile, it writes nothing late.
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeScheduledBackupKeyRecords(store, path, records)
}
