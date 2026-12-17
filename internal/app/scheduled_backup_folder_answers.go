package app

import (
	"io"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A restore reads its backup from the backups' place for as long as that
// takes, holding every other backup and restore meanwhile. A folder whose disk
// answers nothing, as a network share's whose server went, ended nothing it
// was asked: the restore waited without end, its screen saying it was putting
// the backup together, and no backup was made until the server started again.
// What a restore asks of a folder is waited for here. One that answered
// nothing for backupFolderSilent is given up, and the restore ends as one
// whose place doesn't answer, letting go of what it began.
//
// A large file may take far longer with nothing to see of it, where the folder
// is there and the file isn't: a cloud sync folder fetches one whole before it
// gives any of it. So a folder that has answered is asked meanwhile for the
// first file it gave, which is the backup's list: while that comes, the
// restore waits on.

// answeringBackupFolder is a backup folder a restore reads. What is written
// there is waited for as it was: given up, it might still come to be written.
type answeringBackupFolder struct {
	scheduledBackupStore
	app core.App
	// gave is the first file the folder gave.
	gave *atomic.Pointer[string]
}

// restoreBackupStore is the store a restore reads place with. A request to a
// place that isn't a folder ends by itself (scheduled_backup_webdav_moving.go).
func restoreBackupStore(app core.App, place storedScheduledBackup, store scheduledBackupStore) scheduledBackupStore {
	if !place.inFolder() {
		return store
	}
	return newAnsweringBackupFolder(app, store)
}

func newAnsweringBackupFolder(app core.App, store scheduledBackupStore) answeringBackupFolder {
	return answeringBackupFolder{store, app, &atomic.Pointer[string]{}}
}

// askBackupFolder answers what ask finds, or gives it up, left waiting there
// alone, so ask touches nothing its caller goes on with.
func askBackupFolder[Answer any](folder answeringBackupFolder, ask func() (Answer, error)) (Answer, error) {
	type told struct {
		answer Answer
		err    error
	}
	heard := make(chan told, 1)
	go func() {
		found := told{}
		found.err = guardedError(folder.app, "backup folder read", func() (err error) {
			found.answer, err = ask()
			return err
		})
		heard <- found
	}()
	// Nothing for half the while has the folder asked for what it gave before,
	// and that unanswered for the other half is a folder that answers nothing.
	look := time.NewTicker(backupFolderSilent / 2)
	defer look.Stop()
	var answered chan struct{}
	for {
		select {
		case found := <-heard:
			return found.answer, found.err
		case <-look.C:
		}
		if answered != nil {
			select {
			case <-answered:
			default:
				var none Answer
				return none, backupPlaceStalled{backupFolderSilent}
			}
		}
		answered = folder.askAgain()
	}
}

// askAgain asks the folder for the first file it gave; the channel closes once
// it answers, and never where it has given none.
func (folder answeringBackupFolder) askAgain() chan struct{} {
	answered, path := make(chan struct{}), folder.gave.Load()
	if path == nil {
		return answered
	}
	go func() {
		defer close(answered)
		runGuarded(folder.app, "backup folder ask", func() {
			file, err := folder.scheduledBackupStore.Open(*path)
			if err != nil {
				return
			}
			_, _ = file.Read(make([]byte, 1))
			_ = file.Close()
		})
	}()
	return answered
}

func (folder answeringBackupFolder) Open(path string) (io.ReadCloser, error) {
	file, err := askBackupFolder(folder, func() (io.ReadCloser, error) { return folder.scheduledBackupStore.Open(path) })
	if err != nil {
		return nil, err
	}
	return &answeringBackupFile{folder: folder, path: path, file: file}, nil
}

func (folder answeringBackupFolder) Stat(path string) (scheduledBackupStoreEntry, error) {
	return askBackupFolder(folder, func() (scheduledBackupStoreEntry, error) { return folder.scheduledBackupStore.Stat(path) })
}

func (folder answeringBackupFolder) List(path string) ([]scheduledBackupStoreEntry, error) {
	return askBackupFolder(folder, func() ([]scheduledBackupStoreEntry, error) { return folder.scheduledBackupStore.List(path) })
}

// Close lets the folder go (closeScheduledBackupStore).
func (folder answeringBackupFolder) Close() error {
	closeScheduledBackupStore(folder.scheduledBackupStore)
	return nil
}

// answeringBackupFile is a file being read from the folder, much of it at each
// asking.
type answeringBackupFile struct {
	folder answeringBackupFolder
	path   string
	file   io.ReadCloser
	// buffer is what the folder's answers go into — one that comes after the
	// folder was given up finds no one else there —, and came what of the last
	// isn't taken yet.
	buffer, came []byte
	// ended is what the reading ended with: the file's end, or why.
	ended error
	// silent is the folder given up, the file still asked for.
	silent bool
}

// backupFolderAsking is how much of a file one asking is for.
const backupFolderAsking = 256 << 10

func (file *answeringBackupFile) Read(into []byte) (int, error) {
	if len(file.came) == 0 && file.ended == nil {
		if file.buffer == nil {
			file.buffer = make([]byte, backupFolderAsking)
		}
		read, err := askBackupFolder(file.folder, func() (int, error) { return file.file.Read(file.buffer) })
		file.came, file.ended, file.silent = file.buffer[:read], err, placeSilent(err)
		if read > 0 {
			file.folder.gave.CompareAndSwap(nil, &file.path)
		}
	}
	if len(file.came) > 0 {
		taken := copy(into, file.came)
		file.came = file.came[taken:]
		return taken, nil
	}
	return 0, file.ended
}

func (file *answeringBackupFile) Close() error {
	if file.silent {
		// It ends with what it was asked.
		go runGuarded(file.folder.app, "backup folder close", func() { _ = file.file.Close() })
		return nil
	}
	return file.file.Close()
}
