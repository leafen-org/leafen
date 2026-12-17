package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/storedfiles"
)

// The large-file folder may be on another disk than the data folder, linked or
// mounted there. What is written into it is held to the room of the disk it
// is on (data_disk_floor.go): held to the data folder's, uploads went on until
// that disk was full, or were refused while it had room.
//
// While the disk isn't there, nothing goes into it. Mounted, it leaves an
// empty folder behind, on the data folder's own disk: a file put in then was
// taken, and was out of sight the moment the disk came back. The records tell
// that it is away, as they tell a copy of the data (stored_files_away.go).

// errServerDiskAway is a stored file refused while the disk it would go on
// isn't there.
var errServerDiskAway = fmt.Errorf("%w: the disk stored files are on isn't connected", errServerDiskLow)

// storedFilesDisk watches the large-file folder's disk.
var storedFilesDisk = &dataDiskWatch{files: true}

// diskOfStoredFiles is the watch of the disk the large-file folder is on: the
// data folder's where it is on that one, isn't made yet or can't be read.
func diskOfStoredFiles(app core.App) *dataDiskWatch {
	_, known := storedFilesDisk.read(app)
	storedFilesDisk.mu.Lock()
	defer storedFilesDisk.mu.Unlock()
	if known && storedFilesDisk.apart {
		return storedFilesDisk
	}
	return dataDisk
}

// diskApart says whether a disk with that free space and size, read a moment
// ago, is another than the data folder's: one disk, or two that share their
// room, read the same from both.
func diskApart(dataDir string, free, total uint64) bool {
	dataFree, dataTotal, known := dataDiskSpace(dataDir)
	return !known || dataTotal != total || max(free, dataFree)-min(free, dataFree) > total/1000
}

// requireStoredFileRoom refuses a file of incoming bytes put in the
// large-file folder while its disk isn't there, or would fall under its
// floor.
func requireStoredFileRoom(app core.App, incoming int64) error {
	if err := requireStoredFilesThere(app); err != nil {
		return err
	}
	return requireStoredFilesDiskRoom(app, incoming)
}

// requireStoredFilesDiskRoom refuses it for the room alone. The data
// folder's own disk under its floor is still told of, as uploads are often
// the first to find it so.
func requireStoredFilesDiskRoom(app core.App, incoming int64) error {
	disk := diskOfStoredFiles(app)
	if disk != dataDisk {
		_, _ = dataDiskRoom(app)
	}
	return disk.require(app, incoming)
}

// requireImportRoom refuses an import of incoming bytes: they go in the data
// folder, and the files they bring in the large-file folder.
func requireImportRoom(app core.App, incoming int64) error {
	return cmp.Or(requireDataDiskRoom(app, incoming), requireStoredFileRoom(app, 0))
}

// storedFileRoom is how many bytes may still be written for a file spooled
// in the data folder and then put in the large-file folder.
func storedFileRoom(app core.App) (room int64, known bool) {
	room, known = dataDiskRoom(app)
	disk := diskOfStoredFiles(app)
	if disk == dataDisk {
		return room, known
	}
	files, filesKnown := disk.room(app)
	if !known || filesKnown && files < room {
		return files, filesKnown
	}
	return room, known
}

// requireStoredFilesThere is an error while the disk the documents' stored
// files are on isn't there: the large-file folder was on a disk of its own
// when its files were last there (storedFilesThereName), it is on the data
// folder's now, and they are gone. A new disk in its place takes files, as
// does a folder of the data folder's own disk whose files went. What can't be
// read refuses nothing.
func requireStoredFilesThere(app core.App) error {
	dataDir := app.DataDir()
	if !slices.Contains(readStoredFilesThere(dataDir), storedfiles.Folder) || storageApart(dataDir) {
		return nil
	}
	places, err := documentsFilesPlaces(app)
	for _, stored := range places {
		missing, from := 0, 0
		if missing, from, err = stored.lookFor(context.Background(), app); err != nil {
			break
		}
		if 2*missing > from {
			return errors.Join(errServerDiskAway, errStoredFilesAway{folder: placeIn(dataDir, stored.place), missing: missing, from: from})
		}
	}
	if err != nil {
		app.Logger().Warn("whether the stored files are there couldn't be read", "error", err)
	}
	return nil
}

// storageApart says whether the large-file folder is on another disk than the
// data folder now, linked or mounted there.
func storageApart(dataDir string) bool {
	free, total, known := dataDiskSpace(filepath.Join(dataDir, storedfiles.Folder))
	return known && diskApart(dataDir, free, total)
}

// registerStoredFilesDisk keeps every file's record and bytes from being
// saved while their disk isn't there, whichever way they come: an upload
// asks before its bytes are sent too, and an import or a page's copy finds
// out here.
func registerStoredFilesDisk(app core.App) {
	app.OnRecordCreate(filesCollection).BindFunc(func(event *core.RecordEvent) error {
		if err := requireStoredFilesThere(event.App); err != nil {
			return err
		}
		return event.Next()
	})
}
