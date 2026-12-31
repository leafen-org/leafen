package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"

	"leafen.org/leafen/internal/containerstart"
	"leafen.org/leafen/internal/datafiles"
)

// One server serves a data folder at a time (2026-11-06: two `serve`
// processes on one folder each kept their own live copy of a page, so a line
// typed through one landed under another heading once both wrote, and both
// ran the backup schedule and the replica). A server — `serve`, or the
// desktop app's own (local_owner.go) — holds a lock file in the
// folder for as long as it runs, taken before anything in the folder is
// opened or moved; a second one stops there and says so (2026-12-09: a
// `serve` on the app's folder ran beside the app's own server, which took no
// lock, both writing one data.db; the app's window now says another server
// serves its data, startup_recovery.go). Commands that read or copy the data
// beside a running server (backup, doctor, mcp) take no lock.
const serverDataLockName = ".leafen-serve.lock"

// serverDataLockWait is how long a start asks for the lock before it says
// another server has the folder: a command looking whether one does holds it
// for a moment itself (dataFolderServed).
const serverDataLockWait = time.Second

var errServerDataInUse = errors.New("another Leafen server is serving it; stop that one first, or give this one its own folder with --dir")

// serveCommandLine is set when the command line runs `serve` (Execute).
var serveCommandLine bool

var serverDataLock struct {
	mu   sync.Mutex
	dir  string
	file *os.File
}

func registerServerDataLock(pb *pocketbase.PocketBase) {
	pb.OnBootstrap().Bind(&hook.Handler[*core.BootstrapEvent]{
		Id: "leafenServerDataLock",
		// Right after the retired-data refusal, which leaves such a folder
		// as it is, and before the database opens. A start with something
		// left for it took it before that (beginStartWork).
		Priority: -998,
		Func: func(event *core.BootstrapEvent) error {
			makeContainerTempDir()
			// The app's own server is marked before it starts (EnableLocalOwner).
			if processServes(event.App) {
				if err := takeServerDataLock(event.App); err != nil {
					return err
				}
				// A database it may only read would open, and then every change fail.
				if err := datafiles.Writable(filepath.Join(event.App.DataDir(), datafiles.DocumentsFile)); err != nil {
					return fmt.Errorf("the data folder %s: %w%s", event.App.DataDir(), err, folderRefusalSaid(err))
				}
			}
			// Whether apps are tried on this server is settled with its folder in hand (try_apps.go).
			if err := settleTryApps(event.App); err != nil {
				return err
			}
			if processServes(event.App) {
				return keepRoomForDeleting(event)
			}
			return event.Next()
		},
	})
}

// takeServerDataLock takes the folder's lock for a server's start, or says
// why that can't go on.
func takeServerDataLock(app core.App) error {
	if err := holdServerDataLock(app.DataDir()); err != nil {
		return fmt.Errorf("the data folder %s: %w%s", app.DataDir(), err, folderRefusalSaid(err))
	}
	return nil
}

// folderRefusalSaid is what a folder the system refused a write in adds to
// the error: why Leafen can't write there and what to do, a sentence after
// the system's words (internal/containerstart); "" for any other error.
func folderRefusalSaid(err error) string {
	if refusal := containerstart.FolderRefusal(err); refusal != "" {
		return ". " + refusal
	}
	return ""
}

// holdServerDataLock takes the folder's lock for the rest of the process; the
// system lets it go when the process ends, however it ends.
func holdServerDataLock(dataDir string) error {
	serverDataLock.mu.Lock()
	defer serverDataLock.mu.Unlock()
	if serverDataLock.file != nil && serverDataLock.dir == dataDir {
		return nil
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dataDir, serverDataLockName)
	datafiles.MakeFirst(path, 0o600)
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	held := false
	for asked := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if _, held, err = tryExclusiveBackupFileLock(file); err != nil || held || time.Since(asked) > serverDataLockWait {
			break
		}
	}
	if err != nil || !held {
		_ = file.Close()
		if err == nil {
			err = errServerDataInUse
		}
		return err
	}
	if serverDataLock.file != nil {
		_ = serverDataLock.file.Close()
	}
	serverDataLock.dir, serverDataLock.file = dataDir, file
	// What a server that stopped left spooled goes now.
	dropServerSpools(dataDir)
	dropUnfinishedAdministratorBackups(dataDir)
	return nil
}

// releaseServerDataLock lets the folder's lock go before the process ends:
// on Windows the server's program started anew takes it, beside this one
// (server_restart_windows.go).
func releaseServerDataLock() {
	serverDataLock.mu.Lock()
	defer serverDataLock.mu.Unlock()
	if serverDataLock.file != nil {
		_ = serverDataLock.file.Close()
	}
	serverDataLock.dir, serverDataLock.file = "", nil
}
