package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

// A backup that can't be read back is its place's doing, its own, or this
// server's, and a person does something else for each: tries again once the
// place answers, chooses another backup, or makes room here. A file that
// ends early reads the same whether the server sending it broke off or the
// place keeps it cut short — an unexpected end, met wherever its frame was
// being read: the archive's, the seal's, the database's. Only the store
// reading the answer knows which, so every store marks there what its place
// didn't give (errBackupPlaceRead); a file read whole that doesn't hold what
// it should is the backup's, damaged.

var (
	// errBackupPlaceRead is a place that didn't give a file: it refused it,
	// failed, or broke off. A file that isn't there is the backup's, not this.
	errBackupPlaceRead = errors.New("the backup place didn't give the file")
	// errBackupPlaceCut is a server whose answer broke off before its end,
	// among them.
	errBackupPlaceCut = errors.New("the backup place's answer broke off")
	// errBackupListDamaged is a snapshot whose list, read whole, doesn't
	// read as one.
	errBackupListDamaged = errors.New("the backup's list is damaged")
	// errBackupKeysDamaged is a place whose keys, read whole, don't read as
	// keys.
	errBackupKeysDamaged = errors.New("the backup folder's keys.json is not valid")
)

type backupPlaceReadError struct {
	err error
	cut bool
}

func (failure backupPlaceReadError) Error() string {
	if failure.cut {
		return "the answer broke off before its end: " + failure.err.Error()
	}
	return failure.err.Error()
}

func (failure backupPlaceReadError) Unwrap() error { return failure.err }

func (failure backupPlaceReadError) Is(target error) bool {
	return target == errBackupPlaceRead || failure.cut && target == errBackupPlaceCut
}

// backupPlaceOpened is a store's answer to opening a file: its reader, whose
// failures are the place's, or why the place didn't open it. remote says the
// file comes over a connection, which may break off.
func backupPlaceOpened(file io.ReadCloser, err error, remote bool) (io.ReadCloser, error) {
	switch {
	case err == nil:
		return backupPlaceFile{ReadCloser: file, remote: remote}, nil
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, context.Canceled):
		return nil, err
	}
	return nil, backupPlaceReadError{err: err}
}

// backupPlaceFile is a file being read from its place.
type backupPlaceFile struct {
	io.ReadCloser
	remote bool
}

func (file backupPlaceFile) Read(buffer []byte) (int, error) {
	read, err := file.ReadCloser.Read(buffer)
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
		return read, err
	}
	return read, backupPlaceReadError{err: err, cut: file.remote}
}

// What a restore says of a damaged backup, its reason after it, and of a
// damaged replica, of which a place keeps one.
const (
	restoreDamagedMessage        = "That backup is damaged, so restore another one"
	restoreDamagedReplicaMessage = "The replica is damaged, so restore a backup instead"
)

// restoreUnopened is the code of a restore whose backup couldn't be opened
// for a reason worth saying apart from its password not opening it: its
// place, or its list, its keys or a record of its place damaged; "" for any
// other.
func restoreUnopened(err error) string {
	if errors.Is(err, errBackupListDamaged) || errors.Is(err, errBackupKeysDamaged) || backupPlaceGaveTooMuch(err) {
		return errorCodeScheduledBackupSnapshotUnavailable
	}
	return restorePlaceFailureCode(err)
}

// damagedBackup is whether what stopped a restore as it was put together is
// the backup's own: not its place's, not this server's — a file or a folder
// of the restore's that couldn't be made here — and not its being stopped.
func damagedBackup(err error) bool {
	var local *fs.PathError
	return err != nil && restorePlaceFailureCode(err) == "" &&
		(!errors.As(err, &local) || errors.Is(local, fs.ErrNotExist)) &&
		!errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

// backupContentUnopened is why a content a backup names couldn't be opened:
// missing from it, or what its place said.
func backupContentUnopened(content string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return errors.Join(errors.New(content+" is missing"), err)
	}
	return err
}

// restoreStoppedSaid is why a restore from the command line stopped as its
// backup was put together, said as the screens say it: damaged, or its place
// not giving it. What went wrong on this server says so itself.
func restoreStoppedSaid(err error, damaged string) error {
	switch {
	case damagedBackup(err):
		return fmt.Errorf("%s%s: %w", strings.ToLower(damaged[:1]), damaged[1:], err)
	case errors.Is(err, errBackupPlaceRead):
		return fmt.Errorf("couldn't read the backup from its place: %w", err)
	}
	return err
}
