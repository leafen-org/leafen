package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/fsnotify/fsnotify"
)

// A request `leafen setup` left reached the server at its next look, every
// two seconds, and the command looked for the answer every half second: an
// agent's first-run commands each waited up to two and a half seconds on
// nothing (about ten seconds over the four of a first setup). The command
// now marks each request in the data folder's notify folder, the one the
// server's start makes for such word between programs on its data, and the
// server takes the request as the mark appears; it still looks every two
// seconds, for a folder whose changes it isn't told of (one on a network
// share). The command looks for the answer every setupAnswerLookEvery.

const (
	setupRequestMarkPrefix = "setup-request@"
	setupAnswerLookEvery   = 50 * time.Millisecond
	setupReplaceFor        = time.Second
)

// follow takes the requests commands leave, as they are marked and at least
// every setupFollowEvery, while the server runs.
func (keeper *setupKeeper) follow(ctx context.Context, app core.App) {
	ticker := time.NewTicker(setupFollowEvery)
	defer ticker.Stop()
	marked := watchSetupRequestMarks(ctx, keeper.dir)
	for {
		keeper.takeRequest(app)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-marked:
		}
	}
}

// watchSetupRequestMarks says when a command marks a request in dir's notify
// folder, until ctx ends; where the folder can't be watched it says nothing,
// and the two-second look takes the requests.
func watchSetupRequestMarks(ctx context.Context, dir string) <-chan struct{} {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil
	}
	if err := watcher.Add(filepath.Join(dir, core.LocalNotifyDirName)); err != nil {
		_ = watcher.Close()
		return nil
	}
	marked := make(chan struct{}, 1)
	go func() {
		defer watcher.Close()
		// A defect ends the watch; the two-second look takes the requests (panic_guard.go).
		runGuarded(nil, "setup request watch", func() {
			for {
				select {
				case <-ctx.Done():
					return
				case event, open := <-watcher.Events:
					if !open {
						return
					}
					if event.Has(fsnotify.Create) && strings.HasPrefix(filepath.Base(event.Name), setupRequestMarkPrefix) {
						select {
						case marked <- struct{}{}:
						default: // one already waits; its look takes this request too
						}
					}
				case _, open := <-watcher.Errors:
					if !open {
						return
					}
				}
			}
		})
	}()
	return marked
}

// replaceSetupFile puts the file written beside path in its place. Windows
// won't replace a file another program has open. The server writes its
// answer the moment a command marks its request, just as that command opens
// the answer's file to look, and a command leaves its request as the
// server's look may be reading the one before: a refused replace dropped the
// answer, and the command waited out its twelve seconds to say no server
// answered, or failed at once. An open lasts milliseconds, so a refused
// replace is tried again, for up to setupReplaceFor.
func replaceSetupFile(temporary, path string) error {
	for deadline := time.Now().Add(setupReplaceFor); ; time.Sleep(5 * time.Millisecond) {
		err := os.Rename(temporary, path)
		if err == nil || !heldOpenOnWindows(err) || time.Now().After(deadline) {
			return err
		}
	}
}

// heldOpenOnWindows is Windows refusing a file another program has open:
// ERROR_ACCESS_DENIED (5) for a replace, ERROR_SHARING_VIOLATION (32).
func heldOpenOnWindows(err error) bool {
	return runtime.GOOS == "windows" && (errors.Is(err, syscall.Errno(5)) || errors.Is(err, syscall.Errno(32)))
}

// markSetupRequest marks the request just left in dir for the server that
// serves it, and gives back what takes the mark away, once the command is
// done waiting. The mark stays until then, so a watcher that reads the folder
// only after it hears of a change still finds it. A folder no server ever
// served has no notify folder, and gets none.
func markSetupRequest(dir string) (unmark func()) {
	notify := filepath.Join(dir, core.LocalNotifyDirName)
	if info, err := os.Stat(notify); err != nil || !info.IsDir() {
		return func() {}
	}
	mark := filepath.Join(notify, setupRequestMarkPrefix+security.PseudorandomString(10))
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		return func() {}
	}
	return func() { _ = os.Remove(mark) }
}
