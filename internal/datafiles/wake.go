package datafiles

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A service turned on while the server serves has its file opened then, as a
// start would have (Upgrade): kept as it was and brought up to the program's
// steps where it is behind them, made where there is none. Unlike at a start,
// one that can't be opened leaves the service off as it was, and nobody is
// told it is under maintenance: whoever turned it on hears why. And what the
// service does by itself waits (Opening's Begun) until the server has opened
// the service to people — its handlers made, the choice saved —, so that one
// that doesn't get that far has done nothing outside its own file.

// Waking are the files opened as services are turned on, whose work waits for
// Begin; Undo closes them again.
type Waking struct {
	dataDir string
	// services are those whose files opened, in the order they did.
	services []string
	files    []File
	begin    chan struct{}
	once     sync.Once
}

// Wake opens the files that rest now (Rest) and don't once off says which
// services are off, in the order they were registered: those several services
// share before those that need them. The server calls it once at a time, and
// has the services' files answer as before until Begin. The failure of the
// first that couldn't be upgraded or opened is said, and those opened before
// it are closed again.
func Wake(ctx context.Context, dataDir string, off func(service string) bool, tell func(Progress)) (*Waking, *Failure) {
	waking := &Waking{dataDir: dataDir, begin: make(chan struct{})}
	maintenance.Lock()
	keep := maintenance.keep
	maintenance.Unlock()
	opening := beginningBy(ctx, waking.begin)
	for _, file := range Services() {
		if !Resting(file) || restsWhile(file, off) {
			continue
		}
		waking.services, waking.files = append(waking.services, file.Service), append(waking.files, file)
		from, err := upgradeService(opening, dataDir, keep, file, besideReaders, tell)
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			failure := failureOf(file, from, err, time.Now())
			_ = waking.Undo(wakingUndoWait)
			return nil, &failure
		}
	}
	return waking, nil
}

// wakingUndoWait is how long the files opened before one that failed have to
// close.
const wakingUndoWait = 10 * time.Second

// Begin has what the services do by themselves begin, now that they answer
// people, and tells those who follow the set of files (Watch) that these are
// there: a replica sends one made just now.
func (waking *Waking) Begin() {
	waking.once.Do(func() { close(waking.begin) })
	for _, file := range waking.files {
		// Its last start that failed is over, once it opened.
		maintenance.Lock()
		keep := maintenance.keep
		maintenance.Unlock()
		_ = forgetFailure(keep, file.Service)
		announce(file)
	}
}

// Undo closes the files again, their work over before it began, as a server
// closes them as it stops (Close): the services are off as they were.
func (waking *Waking) Undo(limit time.Duration) error {
	return closeAgain(waking.dataDir, waking.services, limit)
}

// WakeKeeps is how many bytes Wake would copy aside before bringing files up
// to this program: those of each it would open that is behind it. One it may
// not write it won't open, so none is opened here either.
func WakeKeeps(ctx context.Context, dataDir string, off func(service string) bool) int64 {
	bytes := int64(0)
	for _, file := range Services() {
		if !Resting(file) || restsWhile(file, off) || file.Itself {
			continue
		}
		path := filepath.Join(dataDir, file.Name)
		info, err := os.Stat(path)
		if err != nil || Writable(path) != nil {
			continue
		}
		if version, err := VersionOf(ctx, file, path); err == nil && version < file.Newest {
			bytes += info.Size()
		}
	}
	return bytes
}
