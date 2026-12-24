package app

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
)

// A snapshot's list is written as it is read (scheduled_backup_manifest_read.go):
// a file at a time, sealed and hashed as it goes to its place, never whole in
// memory. What it says of the snapshot goes around its files, and the bytes
// are the ones json.MarshalIndent makes of the whole list, so every version
// that restores a snapshot reads it as before.

// scheduledBackupListedFiles hands over the files a list names, in turn.
type scheduledBackupListedFiles func(file func(scheduledBackupEntry) error) error

// writeScheduledBackupManifestAt writes a snapshot's list at path in store,
// sealed with a key: what manifest says of the snapshot, and the files files
// hands over in place of manifest's own. It answers the list's SHA-256 as
// kept. What a failure leaves at path the caller clears.
func writeScheduledBackupManifestAt(store scheduledBackupStore, path string, key *scheduledBackupKey,
	manifest scheduledBackupManifest, files scheduledBackupListedFiles) (string, error) {
	output, err := store.Create(path)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	sealed, err := key.writer(io.MultiWriter(output, hash))
	if err != nil {
		return "", errors.Join(err, output.Close())
	}
	listErr := encodeScheduledBackupManifest(sealed, manifest, files)
	if err := errors.Join(listErr, sealed.Close(), output.Close()); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// encodeScheduledBackupManifest writes a list's JSON to output.
func encodeScheduledBackupManifest(output io.Writer, manifest scheduledBackupManifest, files scheduledBackupListedFiles) error {
	manifest.Files = []scheduledBackupEntry{}
	around, err := json.MarshalIndent(manifest, "", " ")
	if err != nil {
		return err
	}
	// A line of its own at the list's own depth: a value's text has no line
	// break in it, and what is deeper starts further in.
	before, after, found := bytes.Cut(around, []byte("\n \"files\": []"))
	if !found {
		return errors.New("the snapshot's list has no place for its files")
	}
	list := bufio.NewWriterSize(output, scheduledBackupSealedPiece)
	_, _ = list.Write(before)
	_, _ = list.WriteString("\n \"files\": [")
	named := 0
	err = files(func(file scheduledBackupEntry) error {
		entry, err := json.MarshalIndent(file, "  ", " ")
		if err != nil {
			return err
		}
		if named > 0 {
			_ = list.WriteByte(',')
		}
		named++
		_, _ = list.WriteString("\n  ")
		// A failure to write stays with the writer: each after it answers it.
		_, err = list.Write(entry)
		return err
	})
	if err != nil {
		return err
	}
	if named > 0 {
		_, _ = list.WriteString("\n ")
	}
	_ = list.WriteByte(']')
	_, _ = list.Write(after)
	return list.Flush()
}
