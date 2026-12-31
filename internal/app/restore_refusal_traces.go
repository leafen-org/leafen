package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/tryapps"
)

// A refused restore left the empty databases and folders PocketBase's start
// makes in the target before any command runs (2026-10-16: data.db,
// auxiliary.db, .notify, .secrets and storage in a folder the restore turned
// away; 2026-12-11: so did a start that failed itself, before the restore
// ran). The restore notes what the target held before that start, and a
// refusal — the command's, or the start's — takes away only what the start made: in a target that held nothing
// of Leafen's, all of it; in a data folder, only the empty folders, so its
// own files always stay. A restore that began putting the backup in place
// and couldn't take it back out keeps everything, its recovery point
// included; one that could is refused like any other, the folder it made
// going too (2026-11-19, Windows: a failed restore left its new folder, and
// trying again was refused as "not fresh"). The start makes the folders above
// a target that isn't there as well, so each of those goes with it, from the
// target up to the first folder that was there before; one that holds
// anything by then stays, with all above it.

// restoreLeafenFiles and restoreLeafenDirs are the top-level entries a data
// folder's start makes; any ".leafen-" entry is Leafen's own as well (a
// served folder holds .leafen-replica-holder, which made a restore into a
// folder only ever started refuse it as the operator's).
var (
	restoreLeafenFiles = map[string]bool{
		"data.db": true, "data.db-wal": true, "data.db-shm": true, "data.db-journal": true,
		"auxiliary.db": true, "auxiliary.db-wal": true, "auxiliary.db-shm": true, "auxiliary.db-journal": true,
	}
	restoreLeafenDirs = map[string]bool{
		"storage": true, core.LocalBackupsDirName: true, core.LocalTempDirName: true, leafenTempDirName: true, core.LocalNotifyDirName: true,
		administratorSecretDirectory: true,
	}
)

// restoreStartedEntries are what else a server's starts keep in a data folder:
// its notes of its setup and its builds, its way out and its own identity, the
// app's window and updates, and the folders its work is done in. A folder of
// the operator's may hold some of these names, so they are Leafen's only beside
// its database (restoreTargetForeignEntry).
var restoreStartedEntries = map[string]bool{
	setupStateFile: true, serverBuildsFile: true, serverIdentityFolder: true,
	tailscaleFolderName: true, addressWatchFolder: true, addressACMEFolder: true, addressTLSFolder: true,
	"bin": true, "updates": true, "desktop.json": true, "window-background": true,
	"tmp": true, ".diagnostics": true, ".app-endpoint-bodies": true, "web_push": true, notionImportSecretDirectory: true,
	appScreenshotsFolder: true, appPagePacksFolder: true,
	workspaceImportDirectory: true, workspaceImportFormerDirectory: true, workspaceExportDirectory: true, instanceProductExportDirectory: true, takeLinkDirectory: true,
	tryapps.MarkName: true,
}

// restoreEntriesStaying names what of a data folder stays where it is as a
// backup is put in its place: what belongs to this computer rather than to the
// data, the lock the command holds, and what the disk keeps for itself.
func restoreEntriesStaying(dataRoot string) ([]string, error) {
	entries, err := os.ReadDir(dataRoot)
	if err != nil {
		return nil, err
	}
	staying := []string{}
	for _, entry := range entries {
		switch name := entry.Name(); name {
		case "bin", "updates", "desktop.json", "window-background", serverDataLockName, keptRoomName:
			staying = append(staying, name)
		default:
			if diskOwnEntry(name) {
				staying = append(staying, name)
			}
		}
	}
	return staying, nil
}

func restoreLeafenEntry(name string, dir bool) bool {
	if strings.HasPrefix(name, ".leafen-") || datafiles.LeftOut(name) {
		return true
	}
	if dir {
		return restoreLeafenDirs[name]
	}
	return restoreLeafenFiles[name]
}

// restoreTargetBefore is what the target held before the start, and the
// folders that weren't there then: the target's own and those above it, the
// nearest first, up to the first that was.
type restoreTargetBefore struct {
	noted   bool
	existed bool
	leafen  bool
	entries map[string]bool
	missing []string
}

// noteRestoreTargetBeforeStart notes the target's entries, before anything
// opens it, when the command about to run is the one given: restore, or
// backup, which turns away a data folder the start found without data.db.
// check, if any, looks at what the command line gives the command then, and
// a refusal of its ends the command before the start makes anything.
func noteRestoreTargetBeforeStart(pb *pocketbase.PocketBase, given *cobra.Command, before *restoreTargetBefore, check func(args []string) error) {
	pb.OnBootstrap().Bind(&hook.Handler[*core.BootstrapEvent]{
		Id:       "leafenTargetBefore-" + given.Name(),
		Priority: -1001,
		Func: func(event *core.BootstrapEvent) error {
			noted := false
			if command, args, err := pb.RootCmd.Find(os.Args[1:]); err == nil && command == given && !before.noted {
				noted = noteRestoreTarget(event.App.DataDir(), before)
				// A folder that holds data is turned away before the start opens it (restore_target_unopened.go).
				if given.Name() == "restore" && before.entries["data.db"] {
					if err := refuseRestoreTargetBeforeStart(event.App.DataDir()); err != nil {
						return err
					}
				}
				if check != nil {
					if err := check(args); err != nil {
						return err
					}
				}
			}
			// A start that fails before the command runs is its refusal too,
			// and takes away what it made the same way.
			if err := event.Next(); err != nil {
				if noted {
					return errors.Join(err, removeRefusedRestoreTraces(pb, before, err))
				}
				return err
			}
			return nil
		},
	})
}

// noteRestoreTarget notes what the target holds before anything opens it,
// and says whether it could.
func noteRestoreTarget(dataDir string, before *restoreTargetBefore) bool {
	entries, err := os.ReadDir(dataDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	before.noted, before.existed, before.entries = true, err == nil, map[string]bool{}
	if !before.existed {
		before.missing = missingFoldersOf(dataDir)
	}
	for _, entry := range entries {
		before.entries[entry.Name()] = true
		before.leafen = before.leafen || restoreLeafenEntry(entry.Name(), restoreEntryIsDir(dataDir, entry))
	}
	return true
}

// restorePublicationError is a restore that failed while putting the backup
// in place and couldn't settle back: what the target holds then is its
// recovery, not a trace.
type restorePublicationError struct{ err error }

func (failure restorePublicationError) Error() string { return failure.err.Error() }
func (failure restorePublicationError) Unwrap() error { return failure.err }

// removeRefusedRestoreTraces takes away what the start made, after a refusal.
func removeRefusedRestoreTraces(pb *pocketbase.PocketBase, before *restoreTargetBefore, refusal error) error {
	if !before.noted || errors.As(refusal, &restorePublicationError{}) {
		return nil
	}
	if err := pb.ClearBootstrap(); err != nil {
		return err
	}
	dataRoot := pb.DataDir()
	entries, err := os.ReadDir(dataRoot)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	removals := []error{}
	for _, entry := range entries {
		if before.entries[entry.Name()] || !restoreLeafenEntry(entry.Name(), entry.IsDir()) {
			continue
		}
		if before.leafen {
			if entry.IsDir() {
				_ = os.Remove(filepath.Join(dataRoot, entry.Name()))
			}
			continue
		}
		removals = append(removals, os.RemoveAll(filepath.Join(dataRoot, entry.Name())))
	}
	// Only an empty folder goes (Remove leaves one holding anything), and
	// the first that stays keeps every folder above it.
	for _, folder := range before.missing {
		if err := os.Remove(folder); err != nil && !errors.Is(err, fs.ErrNotExist) {
			break
		}
	}
	return errors.Join(removals...)
}

// missingFoldersOf is a folder that isn't there and each folder above it
// that isn't either, the nearest first, up to the first that is. One whose
// state can't be read ends the list, so nothing past it is ever taken away.
func missingFoldersOf(folder string) []string {
	path, err := filepath.Abs(folder)
	if err != nil {
		return []string{folder}
	}
	missing := []string{}
	for {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			return missing
		}
		missing = append(missing, path)
		parent := filepath.Dir(path)
		if parent == path {
			return missing
		}
		path = parent
	}
}
