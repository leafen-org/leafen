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
	// What one stopped as it was written to left beside it is that copy's alone.
	if err := DropStagedRestore(dataDir, file); err != nil {
		return "", 0, err
	}
	staged := stagedRestore(dataDir, file)
	if err := copyWhole(copy, staged); err != nil {
		return "", 0, errors.Join(err, removeIfThere(staged))
	}
	return staged, version, nil
}

// Staying is what a service hears of the restore as it is asked what stays
// (File.Stays).
type Staying struct {
	// Later says the copy is no backup but a replica being taken over, whose
	// server may have gone on since: the last that was set stays.
	Later bool
	// Alone says the service's data comes back by itself, the rest of the
	// server's staying where it is.
	Alone bool
	// Noted reads the lines of a kind the server's audit log in place has about
	// apps, the oldest first: what is left to go by where the service's own file
	// can't be read. None where there is no log to read, or it is damaged too.
	Noted func(ctx context.Context, kind string) ([]Noted, error)
}

// Noted is one of those lines: the app by the id its maker gave it, its names
// by language, and how it stood before and after (account.Administered).
type Noted struct {
	App      string
	Names    map[string]string
	From, To string
	At       time.Time
}

// Stay has the copy of a service's file at coming, which is about to take the
// file's place in the data folder, hold what a restore doesn't take back
// (File.Stays): who manages each app, say, is as it was right before the
// restore. It is written into the copy before anything is switched, so that a
// restore cut off at any step brings in a copy that has it, or none; done
// again, it leaves the same. Neither file is open meanwhile. An error is a
// restore that isn't to go on.
func Stay(ctx context.Context, dataDir string, file File, coming string, staying Staying) error {
	if file.Stays == nil {
		return nil
	}
	if _, err := os.Stat(coming); errors.Is(err, os.ErrNotExist) {
		return nil // the backup is from before the service kept any
	} else if err != nil {
		return err
	}
	if err := file.Stays(ctx, filepath.Join(dataDir, file.Name), coming, staying); err != nil {
		return fmt.Errorf("what of %s's data stays as it is now couldn't be kept: %w", file.Service, err)
	}
	return syncWhole(coming)
}

// DropStagedRestore takes away a copy StageRestore left that is never
// switched in: a restore given up, or stopped before its switch.
func DropStagedRestore(dataDir string, file File) error {
	failures := []error{}
	for _, suffix := range append([]string{""}, sidecars...) {
		failures = append(failures, removeIfThere(stagedRestore(dataDir, file)+suffix))
	}
	return errors.Join(failures...)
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
		if _, made, named := AsideOf(entry.Name()); named && made.Before(before) {
			folders = append(folders, filepath.Join(keep, entry.Name()))
		}
	}
	return folders
}

// AsideOf is the service a folder AsideFolder made is of, and when it was made,
// by its name.
func AsideOf(folder string) (service string, made time.Time, named bool) {
	service, rest, found := strings.Cut(folder, asideMark)
	if !found || len(rest) < len(asideTime) {
		return "", time.Time{}, false
	}
	made, err := time.Parse(asideTime, rest[:len(asideTime)])
	return service, made, err == nil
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
