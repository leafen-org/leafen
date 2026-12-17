package datafiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrWholeOnly is the documents' file asked back alone.
var ErrWholeOnly = errors.New("the documents' data.db holds the server's accounts, logins and settings as well: " +
	"it goes back only with a whole restore, which brings all of those back too")

// StageRestore puts a copy of a service's file, taken from a backup, beside
// its place in the data folder, checked first (Check) and whole on the disk,
// so the switch is a rename, and says where it is. Nothing of the service
// changes by it; the server upgrades the file, if it needs it, as it starts.
func StageRestore(ctx context.Context, dataDir, service, copy string) (string, int, error) {
	if service == Documents {
		return "", 0, ErrWholeOnly
	}
	file, ok := Lookup(service)
	if !ok {
		return "", 0, fmt.Errorf("no service named %q keeps a file on this server", service)
	}
	version, err := Check(ctx, file, copy)
	if err != nil {
		return "", 0, err
	}
	staged := stagedRestore(dataDir, file)
	if err := copyWhole(copy, staged); err != nil {
		return "", 0, errors.Join(err, removeIfThere(staged))
	}
	return staged, version, nil
}

// DropStagedRestore takes away a copy StageRestore left that is never
// switched in: a restore given up, or stopped before its switch.
func DropStagedRestore(dataDir string, file File) error {
	return removeIfThere(stagedRestore(dataDir, file))
}

func stagedRestore(dataDir string, file File) string {
	return filepath.Join(dataDir, "."+file.Name+".restoring")
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// AsideFolder makes a new folder in keep for what a restore of a service
// replaces, named by the service and when; a second restore in the same
// second gets a folder of its own rather than the first one's.
func AsideFolder(keep, service string) (string, error) {
	if err := os.MkdirAll(keep, 0o700); err != nil {
		return "", err
	}
	name := service + asideMark + time.Now().UTC().Format(asideTime)
	for turn := 1; ; turn++ {
		folder := filepath.Join(keep, name)
		if turn > 1 {
			folder += fmt.Sprintf("-%d", turn)
		}
		err := os.Mkdir(folder, 0o700)
		if err == nil {
			return folder, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
}

// asideMark and asideTime are how AsideFolder names a folder after the
// service's name, and how long its time reads.
const (
	asideMark = "-before-restore-"
	asideTime = "20060102T150405Z"
)

// AsideBefore are the folders AsideFolder made in keep before a time, by the
// time their names give.
func AsideBefore(keep string, before time.Time) []string {
	folders := []string{}
	entries, err := os.ReadDir(keep)
	if err != nil {
		return folders
	}
	for _, entry := range entries {
		_, rest, found := strings.Cut(entry.Name(), asideMark)
		if !found || len(rest) < len(asideTime) {
			continue
		}
		if made, err := time.Parse(asideTime, rest[:len(asideTime)]); err == nil && made.Before(before) {
			folders = append(folders, filepath.Join(keep, entry.Name()))
		}
	}
	return folders
}

// copyWhole copies a file to target, synced, or leaves an error.
func copyWhole(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	return errors.Join(copyErr, output.Sync(), output.Close())
}
