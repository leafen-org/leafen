package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// What a place keeps in one short file is read whole: the backups' keys
// (keys.json), the replica's owner and both servers' beats, and the server
// each snapshot names as its writer. Leafen writes each in a few hundred
// bytes, the keys in as much again for each password whose key the place
// keeps. The place gives them, though, and one that gives a file with no end
// — broken, or meaning harm — would fill the server's memory, so no more of
// one is read than scheduledBackupRecordMost. A longer one isn't what Leafen
// wrote: it is the place's failure, said as such, and what it holds stays as
// it is.

// scheduledBackupRecordMost is how long a record is read, and written:
// thousands of keys.
const scheduledBackupRecordMost = 4 << 20

// errScheduledBackupRecordTooLong is a record longer than that.
var errScheduledBackupRecordTooLong = errors.New("longer than Leafen ever writes it")

// backupPlaceGaveTooMuch is a place that gave a record, or an answer, longer
// than any it gives Leafen (scheduled_backup_s3_answers.go): it answered, so
// it is no place that stopped answering.
func backupPlaceGaveTooMuch(err error) bool {
	return errors.Is(err, errScheduledBackupRecordTooLong) || errors.Is(err, errS3AnswerTooLong)
}

// scheduledBackupStoreReadAll reads a record of the store whole.
func scheduledBackupStoreReadAll(store scheduledBackupStore, source string) ([]byte, error) {
	input, err := store.Open(source)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	raw, err := io.ReadAll(io.LimitReader(input, scheduledBackupRecordMost+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > scheduledBackupRecordMost {
		return nil, backupPlaceReadError{err: fmt.Errorf("%s at the backup location is %w, so it wasn't read", source, errScheduledBackupRecordTooLong)}
	}
	return raw, nil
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
	return store.Replace(path, encoded)
}
