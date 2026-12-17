package commandline

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// A stop typed in the terminal — Ctrl-C — or its window closing comes to a
// program as a signal, which os/signal gives. A window program that took its
// terminal's console after its start (Prepare, on Windows) hears none: the
// console it took forgot who listens, Go among them, and a stop ended it
// where it stood — a backup half written and left there with no word, a
// server without putting its data in order. What follows a stop follows
// both, the signals and FollowStop. The console tells of the first stop; a
// second one, or one nobody follows, ends the program at once, as a signal
// nobody takes does.

var (
	stopMu        sync.Mutex
	stopFollowers = map[chan struct{}]bool{}
)

// FollowStop is closed at a stop the terminal's console tells the program of
// where signals don't; leave ends the following.
func FollowStop() (stopped <-chan struct{}, leave func()) {
	told := make(chan struct{})
	stopMu.Lock()
	stopFollowers[told] = true
	stopMu.Unlock()
	return told, func() {
		stopMu.Lock()
		delete(stopFollowers, told)
		stopMu.Unlock()
	}
}

// tellStop tells those who follow of a stop, and says whether anyone did.
func tellStop() bool {
	stopMu.Lock()
	defer stopMu.Unlock()
	anyone := len(stopFollowers) > 0
	for told := range stopFollowers {
		close(told)
		delete(stopFollowers, told)
	}
	return anyone
}

// StopContext is a context that ends at a stop, by signal or the terminal's
// console, or with parent; release ends the listening.
func StopContext(parent context.Context) (ctx context.Context, release context.CancelFunc) {
	ctx, release = signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	stopped, leave := FollowStop()
	go func() {
		select {
		case <-stopped:
			release()
		case <-ctx.Done():
			leave()
		}
	}()
	return ctx, release
}
