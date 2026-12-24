package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// A snapshot's list (snapshot.json, sealed or not) names every kept file of
// the data folder: half a million files make it about a hundred megabytes. It
// is read a value at a time (replica_list_read.go), never whole: the bytes as
// kept are hashed as they pass, a sealed one is opened as it is read, and each
// file it names goes to its reader, which keeps what it needs — the contents a
// pruning keeps, the count and size the list of backups shows — or, with
// none, every file in the list's Files, to restore it. What says the list's
// form is checked as soon as it is read, and what a list that fails gave is
// handed on to no one but its reader, which drops it.

// scheduledBackupListUnread is a list the place didn't give whole: the place
// failing as it was read, not the list.
type scheduledBackupListUnread struct{ error }

func (unread scheduledBackupListUnread) Unwrap() error { return unread.error }

// readScheduledBackupManifestAt reads the list at path in store, opened with
// key if sealed, each file it names handed to file (kept in Files with none).
// It answers the list's SHA-256 as kept, too.
func readScheduledBackupManifestAt(store scheduledBackupStore, path string, key *scheduledBackupKey,
	file func(scheduledBackupEntry) error) (scheduledBackupManifest, string, error) {
	input, err := store.Open(path)
	if err != nil {
		return scheduledBackupManifest{}, "", err
	}
	defer input.Close()
	return readScheduledBackupManifestFrom(input, key, file)
}

// readScheduledBackupManifestFrom reads a list from input, as
// readScheduledBackupManifestAt does.
func readScheduledBackupManifestFrom(input io.Reader, key *scheduledBackupKey,
	file func(scheduledBackupEntry) error) (scheduledBackupManifest, string, error) {
	hash := sha256.New()
	kept := &manifestPlaceInput{reader: io.TeeReader(input, hash)}
	var manifest scheduledBackupManifest
	var err error
	if key == nil {
		manifest, err = decodeScheduledBackupManifestFrom(kept, file)
	} else {
		reader, writer := io.Pipe()
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			// A defect in opening it is the read's error (panic_guard.go).
			writer.CloseWithError(guardedError(nil, "backup list opening", func() error { return key.openSealed(writer, kept) }))
		}()
		// The opening's own failure is the one the list reads; one read no
		// further ends it.
		manifest, err = decodeScheduledBackupManifestFrom(reader, file)
		reader.Close()
		<-ended
	}
	if err == nil {
		// Nothing is left of a whole list: what was hashed is all of it.
		_, err = io.Copy(io.Discard, kept)
	}
	if kept.err != nil {
		return scheduledBackupManifest{}, "", scheduledBackupListUnread{kept.err}
	}
	if err != nil {
		return scheduledBackupManifest{}, "", err
	}
	return manifest, hex.EncodeToString(hash.Sum(nil)), nil
}

// manifestPlaceInput is a list as the place gives it; err is the place's
// failure, if it failed.
type manifestPlaceInput struct {
	reader io.Reader
	err    error
}

func (input *manifestPlaceInput) Read(buffer []byte) (int, error) {
	read, err := input.reader.Read(buffer)
	if err != nil && err != io.EOF && input.err == nil {
		input.err = err
	}
	return read, err
}

// errScheduledBackupListNamesInvalid is a list naming a file a snapshot
// can't hold.
var errScheduledBackupListNamesInvalid = errors.New("the snapshot names a file it can't hold")

// decodeScheduledBackupManifestFrom reads an opened list a value at a time.
func decodeScheduledBackupManifestFrom(input io.Reader, file func(scheduledBackupEntry) error) (scheduledBackupManifest, error) {
	list := newReplicaListReader(input, errBackupListDamaged)
	manifest := scheduledBackupManifest{}
	formatRead, versionRead := false, false
	err := list.object(func(name string) error {
		switch name {
		case "format":
			formatRead = true
			return list.value(&manifest.Format)
		case "formatVersion":
			versionRead = true
			return list.value(&manifest.FormatVersion)
		case "createdAt":
			return list.value(&manifest.CreatedAt)
		case "schemaVersion":
			return list.value(&manifest.SchemaVersion)
		case "release":
			return list.value(&manifest.Release)
		case "database":
			return list.value(&manifest.Database)
		case "services":
			return list.value(&manifest.Services)
		case "files":
			// A list of another form says so before any of its files is taken.
			if formatRead && versionRead {
				if err := scheduledBackupManifestForm(manifest); err != nil {
					return err
				}
			}
			return list.values(func() error {
				entry := scheduledBackupEntry{}
				if err := list.value(&entry); err != nil {
					return err
				}
				if !sha256Pattern.MatchString(entry.SHA256) || !scheduledBackupEntryPathValid(entry.Path) || entry.Bytes < 0 ||
					(entry.Blob != "" && !sha256Pattern.MatchString(entry.Blob)) {
					return errScheduledBackupListNamesInvalid
				}
				if file == nil {
					manifest.Files = append(manifest.Files, entry)
					return nil
				}
				return file(entry)
			})
		}
		return list.skip()
	})
	if err == nil {
		err = list.end()
	}
	var syntax *json.SyntaxError
	var typed *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typed) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		err = fmt.Errorf("%w: %w", errBackupListDamaged, err)
	}
	if err != nil {
		return scheduledBackupManifest{}, err
	}
	if err := scheduledBackupManifestForm(manifest); err != nil {
		return scheduledBackupManifest{}, err
	}
	if manifest.Database.Path != "data.db" || !sha256Pattern.MatchString(manifest.Database.SHA256) {
		return scheduledBackupManifest{}, errScheduledBackupNotFolderSnapshot
	}
	return manifest, checkScheduledBackupServices(manifest.Services)
}

var errScheduledBackupNotFolderSnapshot = errors.New("not a Leafen folder snapshot")

// scheduledBackupManifestForm checks what says a list's form.
func scheduledBackupManifestForm(manifest scheduledBackupManifest) error {
	if isRetiredProductFormat(manifest.Format) {
		return errRetiredProductData
	}
	if manifest.Format != scheduledBackupFormat || manifest.FormatVersion != scheduledBackupFormatVersion {
		return errScheduledBackupNotFolderSnapshot
	}
	return nil
}
