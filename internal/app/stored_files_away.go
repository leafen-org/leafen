package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// Stored files that went without anyone deleting them. The disk the
// large-file folder is on may go away. Where it was linked, the link leads
// nowhere and a copy of the data folder stops there (data_folder_walk.go);
// where it was mounted, an empty folder stays, which reads as every file
// deleted: a backup said it went well with none of them, and went on until
// the last one that held them made room for it, and the continuous replica
// took them out of its list, the copies gone with the originals.
//
// The records tell the two apart, as a file people delete loses its record
// with its bytes. Each folder whose files records name (storedFilesPlaces) is
// asked for a few dozen of those: where most of them aren't there, and three
// at least — one lost file is no lost disk —, the folder is away, and a copy
// stops and says so (requireStoredFiles).
//
// A server whose files are gone for good, or that was brought here with its
// data.db alone, still backs up what it has: a folder counts as away only
// once its files were there before, as a note in the data folder keeps
// (storedFilesThereName) and the replica's list does. What a disk that died
// held comes back with a restore; without one, taking the note away lets the
// rest be backed up.

const (
	// storedFilesAsked is how many of a folder's files are looked for, and
	// storedFilesAwayLeast how many of them must be gone.
	storedFilesAsked     = 40
	storedFilesAwayLeast = 3
	// storedFilesAskAgain is how long after they are looked for once more:
	// files on their way in or out then have arrived or gone.
	storedFilesAskAgain = 2 * time.Second
	// storedFilesThereName is the note of the folders whose files were there
	// when last looked for. It lies with the data it is about, so other data
	// restored in its place begins without it, and no copy holds it.
	storedFilesThereName = ".leafen-files-there.json"
)

// storedFilesGoneSaid are the folders whose files were gone before, said once
// by this process.
var storedFilesGoneSaid sync.Map

// errStoredFilesAway is a folder whose files went without being deleted.
type errStoredFilesAway struct {
	folder        string
	missing, from int
}

func (away errStoredFilesAway) Error() string {
	return fmt.Sprintf("%s: %d of the %d files looked for there are missing though nobody deleted them (is the disk they are on connected?), "+
		"so a copy would be without them", away.folder, away.missing, away.from)
}

// storedFilesAway says whether a copy of the data folder stopped because
// files of it are away: a folder's that went, or a link that leads nowhere.
func storedFilesAway(err error) bool {
	return errors.As(err, &errStoredFilesAway{}) || errors.Is(err, errDataFolderLinkAway)
}

// storedFilesPlace is a folder of the data folder whose files records name.
type storedFilesPlace struct {
	// place is where it is, with "/" between its parts.
	place string
	// named are some of the files its records name, by their place.
	named func(ctx context.Context, most int) ([]string, error)
}

// storedFilesPlaces are the folders records name files in: the documents'
// attachments, the apps' files, and each service's area.
func storedFilesPlaces(app core.App) ([]storedFilesPlace, error) {
	places, err := documentsFilesPlaces(app)
	if err != nil {
		return nil, err
	}
	for _, area := range storedfiles.Areas() {
		file, found := datafiles.Lookup(area.Service())
		if !found || file.Stored == nil {
			continue
		}
		places = append(places, storedFilesPlace{place: area.Place(), named: func(ctx context.Context, most int) ([]string, error) {
			return datafiles.StoredKeys(ctx, app.DataDir(), file, most)
		}})
	}
	return places, nil
}

// documentsFilesPlaces are the documents' own: their attachments', and the
// apps' files.
func documentsFilesPlaces(app core.App) ([]storedFilesPlace, error) {
	files, err := app.FindCachedCollectionByNameOrId(filesCollection)
	if err != nil {
		return nil, err
	}
	keys := func(query string) func(context.Context, int) ([]string, error) {
		return func(ctx context.Context, most int) ([]string, error) {
			named := []string{}
			err := app.DB().NewQuery(query).WithContext(ctx).Bind(dbx.Params{"most": most}).Column(&named)
			return named, err
		}
	}
	return []storedFilesPlace{
		{place: storedfiles.Folder + "/" + files.BaseFilesPath(), named: keys(`SELECT [[id]] || '/' || [[blob]] FROM {{leafen_files}}
			WHERE [[blob]] <> '' ORDER BY [[id]] LIMIT {:most}`)},
		{place: storedfiles.Folder + "/" + strings.TrimSuffix(appPackageFileStorePrefix, "/"), named: keys(`SELECT DISTINCT [[sha256]]
			FROM {{leafen_app_package_files}} WHERE COALESCE(length([[data]]), 0) < [[size]] LIMIT {:most}`)},
	}, nil
}

// lookFor counts those of a place's files that aren't there, of how many:
// none where its records can't be read — a service's file of another version,
// or damaged —, which says nothing of the files and stops no copy.
func (stored storedFilesPlace) lookFor(ctx context.Context, app core.App) (missing, from int, err error) {
	dataDir := app.DataDir()
	named, err := stored.named(ctx, storedFilesAsked)
	if ctx.Err() != nil {
		return 0, 0, ctx.Err()
	}
	if err != nil {
		app.Logger().Warn("which stored files a folder holds couldn't be read", "folder", stored.place, "error", err)
		return 0, 0, nil
	}
	for _, name := range named {
		if _, err := os.Stat(placeIn(dataDir, stored.place+"/"+name)); errors.Is(err, fs.ErrNotExist) {
			missing++
		} else if err != nil {
			return 0, 0, err
		}
	}
	return missing, len(named), nil
}

func storedFilesMostlyGone(missing, from int) bool {
	return missing >= storedFilesAwayLeast && 2*missing > from
}

// requireStoredFiles is an error where a folder's stored files went without
// being deleted since they were last there: as the note says, or as gone
// does, the places of files that were there and aren't.
func requireStoredFiles(ctx context.Context, app core.App, gone ...string) error {
	dataDir := app.DataDir()
	places, err := storedFilesPlaces(app)
	if err != nil {
		return err
	}
	there := readStoredFilesThere(dataDir)
	seen := slices.Clone(there)
	wasThere := func(place string) bool {
		went := 0
		for _, file := range gone {
			if strings.HasPrefix(file, place+"/") {
				went++
			}
		}
		return went >= storedFilesAwayLeast || slices.Contains(there, place)
	}
	// The files of a service halfway through its restore aren't its records' (service_restored_halfway.go).
	halfway := servicePathsWaiting(dataDir)
	for _, stored := range places {
		if halfway(stored.place + "/") {
			continue
		}
		missing, from, err := stored.lookFor(ctx, app)
		if err == nil && storedFilesMostlyGone(missing, from) && wasThere(stored.place) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(storedFilesAskAgain):
			}
			missing, from, err = stored.lookFor(ctx, app)
		}
		switch {
		case err != nil:
			return err
		case storedFilesMostlyGone(missing, from) && wasThere(stored.place):
			return errStoredFilesAway{folder: placeIn(dataDir, stored.place), missing: missing, from: from}
		case storedFilesMostlyGone(missing, from):
			if _, said := storedFilesGoneSaid.LoadOrStore(stored.place, true); said {
				continue
			}
			log.Printf("leafen: %d of the %d files looked for in %s aren't there, nor were they before: a copy of the data folder goes without them",
				missing, from, placeIn(dataDir, stored.place))
		case from-missing >= storedFilesAwayLeast && !slices.Contains(seen, stored.place):
			seen = append(seen, stored.place)
		}
	}
	// The large-file folder itself is noted while it is on a disk of its own,
	// so files aren't put in its place once it goes (stored_files_disk.go).
	if apart := storageApart(dataDir) || requireStoredFilesThere(app) != nil; apart != slices.Contains(seen, storedfiles.Folder) {
		if seen = slices.DeleteFunc(seen, func(place string) bool { return place == storedfiles.Folder }); apart {
			seen = append(seen, storedfiles.Folder)
		}
	}
	if !slices.Equal(seen, there) {
		if err := writeRestoreFile(dataDir, storedFilesThereName, seen); err != nil {
			app.Logger().Warn("the note of where stored files are couldn't be kept", "error", err)
		}
	}
	return nil
}

func readStoredFilesThere(dataDir string) []string {
	there := []string{}
	// dropped read: a note that can't be read says no folder's files were there
	_ = readRestoreFile(filepath.Join(dataDir, storedFilesThereName), &there)
	return there
}

// noteStoredFilesThere notes, as the server starts, the folders whose files
// are there, so the first backup of a server that kept files finds them gone
// as later ones do.
func noteStoredFilesThere(ctx context.Context, app core.App) {
	if err := requireStoredFiles(ctx, app); err != nil && ctx.Err() == nil {
		app.Logger().Error("the server's stored files aren't all there", "error", err)
	}
}
