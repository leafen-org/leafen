package storedfiles

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A service's area is put back as a backup held it while no server serves
// the data folder. The area may be on another disk than the data folder:
// where a disk filled up, the large-file folder, or one area alone, was moved
// to another and linked from here, or another disk is mounted in its place.
// Nothing is renamed from one disk to another, so a restore works within the
// area: what the backup held is put together in a folder of the area's own,
// however long that takes, and is then switched in by renames; what it
// replaces goes into another, unless it can go beside the service's records
// (internal/app's backup_restore_service_switch.go). No key Put makes could
// be in either, so a service never reads them and the clean-up passes them
// over, and copies of the data folder leave them out (OfRestore).
const (
	restoringPrefix = ".restoring-"
	keptPrefix      = ".before-restore-"
	// folderTime is the time in a folder's name after its prefix.
	folderTime = "20060102T150405Z"
)

// OfRestore says whether a place in the data folder, "/" between its parts,
// is a folder a restore made in a service's area or at the top of the
// large-file folder, or in one.
func OfRestore(place string) bool {
	if place == Folder+"/"+RestoreFolder || strings.HasPrefix(place, Folder+"/"+RestoreFolder+"/") {
		return true
	}
	rest, ok := strings.CutPrefix(place, Folder+"/"+ServicesFolder+"/")
	if !ok {
		return false
	}
	_, rest, _ = strings.Cut(rest, "/")
	return strings.HasPrefix(rest, restoringPrefix) || strings.HasPrefix(rest, keptPrefix)
}

// NewRestoring makes a folder in the area for its files as a backup held
// them.
func (area Area) NewRestoring(dataDir string) (string, error) {
	return area.newFolder(dataDir, restoringPrefix)
}

// NewKept makes a folder in the area for the files a restore replaces there.
func (area Area) NewKept(dataDir string) (string, error) {
	return area.newFolder(dataDir, keptPrefix)
}

// Restoring are the folders NewRestoring made that are there still.
func (area Area) Restoring(dataDir string) []string {
	folders := []string{}
	path := filepath.Join(dataDir, filepath.FromSlash(area.Place()))
	entries, err := os.ReadDir(path)
	if err != nil {
		return folders
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), restoringPrefix) {
			folders = append(folders, filepath.Join(path, entry.Name()))
		}
	}
	return folders
}

// KeptBefore are the folders NewKept made before a time, by the time their
// names give.
func (area Area) KeptBefore(dataDir string, before time.Time) []string {
	folders := []string{}
	path := filepath.Join(dataDir, filepath.FromSlash(area.Place()))
	entries, err := os.ReadDir(path)
	if err != nil {
		return folders
	}
	for _, entry := range entries {
		rest, found := strings.CutPrefix(entry.Name(), keptPrefix)
		if !found || len(rest) < len(folderTime) {
			continue
		}
		if made, err := time.Parse(folderTime, rest[:len(folderTime)]); err == nil && made.Before(before) {
			folders = append(folders, filepath.Join(path, entry.Name()))
		}
	}
	return folders
}

// Entries are the paths of what the area's folder holds at its top, a
// restore's own folders aside: what a restore replaces.
func (area Area) Entries(dataDir string) ([]string, error) {
	folder, err := area.folder(dataDir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, entry := range entries {
		if !OfRestore(area.Place() + "/" + entry.Name()) {
			paths = append(paths, filepath.Join(folder, entry.Name()))
		}
	}
	return paths, nil
}

// folder is the area's folder, made where the service has put nothing in
// yet. A link to a folder that isn't there now is an error: its disk away,
// nothing is made in its place.
func (area Area) folder(dataDir string) (string, error) {
	path := dataDir
	for part := range strings.SplitSeq(area.Place(), "/") {
		path = filepath.Join(path, part)
		_, err := os.Stat(path)
		if err == nil {
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if _, err := os.Lstat(path); err == nil {
			return "", fmt.Errorf("%s leads to a folder that isn't there now (is its disk connected?)", path)
		}
		if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	return path, nil
}

// newFolder makes a folder in the area, named by what it is for and when; a
// second in the same second gets a name of its own.
func (area Area) newFolder(dataDir, prefix string) (string, error) {
	folder, err := area.folder(dataDir)
	if err != nil {
		return "", err
	}
	name := filepath.Join(folder, prefix+time.Now().UTC().Format(folderTime))
	for turn := 1; ; turn++ {
		path := name
		if turn > 1 {
			path += fmt.Sprintf("-%d", turn)
		}
		if err := os.Mkdir(path, 0o700); err == nil || !errors.Is(err, os.ErrExist) {
			return path, err
		}
	}
}
