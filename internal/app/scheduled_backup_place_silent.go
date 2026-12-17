package app

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

// A backup's place that takes what it is asked and answers nothing: a
// storage or a WebDAV server whose disk hangs, or a folder of the server's
// own on a network share that does. The run waited for it, and with it every
// backup after it, its screen saying it was backing up and no administrator
// told. A run now ends once nothing it asked the place for moved for
// webdavBackupStill, and fails as one whose place doesn't answer: tried again
// an hour on, and told the administrators from the second in a row. A request
// is watched as it goes (scheduled_backup_webdav_moving.go), so a place slow
// to take a large backup isn't taken for a silent one; what a folder is asked
// is watched here.

const (
	// backupPlaceLook is how often a run looks whether its folder answers.
	backupPlaceLook = 5 * time.Second
	// backupFolderFlushBytes is how much of a file written to a folder may
	// take a second more to reach its disk as the file ends, in one call with
	// nothing to see of it: a slow disk is given the time its size takes.
	backupFolderFlushBytes = 1 << 20
)

// placeSilent is whether a run's failure is its place answering nothing.
func placeSilent(err error) bool {
	var stalled backupPlaceStalled
	return errors.As(err, &stalled)
}

// askedBackupPlace is what a run waits for at its place.
type askedBackupPlace struct {
	// giveUp ends what the run asks the place, for a place that stalled.
	giveUp context.CancelCauseFunc
	mu     sync.Mutex
	asking int
	// moved is when the place last answered, or was asked with nothing
	// before it unanswered.
	moved time.Time
}

// ask notes the place asked for something that may take allowed with nothing
// to see of it, until the returned call hears its answer.
func (asked *askedBackupPlace) ask(allowed time.Duration) func(error) error {
	asked.mu.Lock()
	defer asked.mu.Unlock()
	if at := time.Now().Add(allowed); asked.asking == 0 || allowed > 0 && at.After(asked.moved) {
		asked.moved = at
	}
	asked.asking++
	return func(err error) error {
		asked.mu.Lock()
		defer asked.mu.Unlock()
		asked.asking--
		asked.moved = time.Now()
		var stalled backupPlaceStalled
		if errors.As(err, &stalled) {
			asked.giveUp(stalled)
		}
		return err
	}
}

// silentFor is how long the place has answered nothing it was asked.
func (asked *askedBackupPlace) silentFor(now time.Time) time.Duration {
	asked.mu.Lock()
	defer asked.mu.Unlock()
	if asked.asking == 0 {
		return 0
	}
	return now.Sub(asked.moved)
}

// askedBackupStore is a run's store, what it is asked noted. A place given up
// is asked nothing more but to let go of what the run began there.
type askedBackupStore struct {
	scheduledBackupStore
	ctx   context.Context
	asked *askedBackupPlace
}

func (store askedBackupStore) over() error {
	var stalled backupPlaceStalled
	if errors.As(context.Cause(store.ctx), &stalled) {
		return stalled
	}
	return nil
}

func askBackupStore[Answer any](store askedBackupStore, ask func() (Answer, error)) (Answer, error) {
	if err := store.over(); err != nil {
		var none Answer
		return none, err
	}
	heard := store.asked.ask(0)
	answer, err := ask()
	return answer, heard(err)
}

func (store askedBackupStore) does(ask func() error) error {
	_, err := askBackupStore(store, func() (struct{}, error) { return struct{}{}, ask() })
	return err
}

func (store askedBackupStore) MakeDir(path string) error {
	return store.does(func() error { return store.scheduledBackupStore.MakeDir(path) })
}

func (store askedBackupStore) Create(path string) (io.WriteCloser, error) {
	writer, err := askBackupStore(store, func() (io.WriteCloser, error) { return store.scheduledBackupStore.Create(path) })
	if err != nil {
		return nil, err
	}
	return &askedBackupWriter{WriteCloser: writer, store: store}, nil
}

type askedBackupWriter struct {
	io.WriteCloser
	store   askedBackupStore
	written int64
}

func (writer *askedBackupWriter) Write(data []byte) (int, error) {
	written, err := askBackupStore(writer.store, func() (int, error) { return writer.WriteCloser.Write(data) })
	writer.written += int64(written)
	return written, err
}

// Close goes to the place given up too, so what holds the file lets it go.
func (writer *askedBackupWriter) Close() error {
	heard := writer.store.asked.ask(time.Duration(writer.written/backupFolderFlushBytes) * time.Second)
	return heard(writer.WriteCloser.Close())
}

func (store askedBackupStore) Open(path string) (io.ReadCloser, error) {
	reader, err := askBackupStore(store, func() (io.ReadCloser, error) { return store.scheduledBackupStore.Open(path) })
	if err != nil {
		return nil, err
	}
	return askedBackupReader{reader, store}, nil
}

type askedBackupReader struct {
	io.ReadCloser
	store askedBackupStore
}

func (reader askedBackupReader) Read(buffer []byte) (int, error) {
	return askBackupStore(reader.store, func() (int, error) { return reader.ReadCloser.Read(buffer) })
}

func (store askedBackupStore) Stat(path string) (scheduledBackupStoreEntry, error) {
	return askBackupStore(store, func() (scheduledBackupStoreEntry, error) { return store.scheduledBackupStore.Stat(path) })
}

func (store askedBackupStore) Rename(from, to string) error {
	return store.does(func() error { return store.scheduledBackupStore.Rename(from, to) })
}

func (store askedBackupStore) List(path string) ([]scheduledBackupStoreEntry, error) {
	return askBackupStore(store, func() ([]scheduledBackupStoreEntry, error) { return store.scheduledBackupStore.List(path) })
}

func (store askedBackupStore) RemoveAll(path string) error {
	heard := store.asked.ask(0)
	return heard(store.scheduledBackupStore.RemoveAll(path))
}

func (store askedBackupStore) Replace(path string, content []byte) error {
	return store.does(func() error { return store.scheduledBackupStore.Replace(path, content) })
}

func (store askedBackupStore) Sync(path string) error {
	return store.does(func() error { return store.scheduledBackupStore.Sync(path) })
}

// writeSnapshot writes a run's snapshot to its place. One given up since its
// folder answers nothing is left waiting there, as nothing ends what a folder
// is asked: the runs after it fail the same way, starting nothing more there,
// until it ends.
func (runner *scheduledBackupRunner) writeSnapshot(ctx context.Context, schedule storedScheduledBackup, secret scheduledBackupSecret,
	now time.Time) (scheduledBackupOutcome, error) {
	if runner.left != nil {
		select {
		case <-runner.left:
			runner.left = nil
		default:
			return scheduledBackupOutcome{}, backupPlaceStalled{webdavBackupStill}
		}
	}
	placeCtx, giveUp := context.WithCancelCause(ctx)
	defer giveUp(nil)
	asked := &askedBackupPlace{giveUp: giveUp}
	outcome, ended := scheduledBackupOutcome{}, make(chan struct{})
	var runErr error
	go func() {
		defer close(ended)
		// A defect in it is its failure (panic_guard.go).
		runErr = guardedError(runner.app, "scheduled backup snapshot", func() error {
			store, err := openScheduledBackupStore(placeCtx, runner.app, schedule)
			if err != nil {
				return err
			}
			defer closeScheduledBackupStore(store)
			outcome, err = writeScheduledBackupSnapshotWith(placeCtx, runner.app, askedBackupStore{store, placeCtx, asked},
				schedule.Keep, secret, now)
			return err
		})
	}()
	folder := schedule.inFolder()
	look := time.NewTicker(min(backupPlaceLook, webdavBackupStill))
	defer look.Stop()
	for {
		select {
		case <-ended:
			// Whatever a run met as its place was given up, that is why it failed.
			var stalled backupPlaceStalled
			if runErr != nil && errors.As(context.Cause(placeCtx), &stalled) {
				return outcome, stalled
			}
			return outcome, runErr
		case at := <-look.C:
			if !folder || asked.silentFor(at) < webdavBackupStill {
				continue
			}
			stalled := backupPlaceStalled{webdavBackupStill}
			giveUp(stalled)
			runner.left = ended
			return scheduledBackupOutcome{}, stalled
		}
	}
}
