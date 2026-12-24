package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// A service restored alone gets its file and its files in the large-file
// folder together, or keeps both as they were: its records with other files
// than theirs would be a service whose files don't open. All of it is put
// together first, each part on the disk it belongs on — the large-file folder
// may be on another than the data folder (data_folder_walk.go) —, however
// long that takes; nothing of the service has changed by then, and what fails
// or is stopped there changes nothing. The switch is then renames alone, each
// within one disk, a moment whatever the size. Its note lists them before the
// first: a rename that fails has those before it taken back, and where the
// program or the computer stopped in between, the next start goes on from the
// note (settleServiceSwitch) before any service opens its file.

// serviceSwitchName is the switch's note. It lies in the data folder with the
// data it is about: a whole restore or a reset that takes a half-switched
// service's data aside takes its note along, and undone, brings both back.
const serviceSwitchName = ".leafen-service-switch.json"

// serviceSwitch is the switch of a service's restore. Its places are in the
// data folder, whatever that is called at the next start.
type serviceSwitch struct {
	Service     string `json:"service"`
	Snapshot    string `json:"snapshot"`
	RequestedBy string `json:"requestedBy,omitempty"`
	// Made is when the backup was made, and At when it goes in (serviceRestoreRecord).
	Made string `json:"made,omitempty"`
	At   int64  `json:"at,omitempty"`
	// CommandLine is one restore-service made.
	CommandLine bool `json:"commandLine,omitempty"`
	// Before is the folder what it replaces goes into, and FilesBefore the
	// one in the service's area its files go into where they can't leave the
	// disk they are on.
	Before      string              `json:"before,omitempty"`
	FilesBefore string              `json:"filesBefore,omitempty"`
	Moves       []serviceSwitchMove `json:"moves"`
	// Back is a switch that couldn't finish, for Cause, being taken back.
	Back  bool   `json:"back,omitzero"`
	Cause string `json:"cause,omitempty"`
}

// from are the places the switch moves something from.
func (change *serviceSwitch) from(dataDir string) []string {
	paths := []string{}
	for _, move := range change.Moves {
		paths = append(paths, placeIn(dataDir, move.From))
	}
	return paths
}

type serviceSwitchMove struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Beside is what SQLite keeps beside the service's file, gone once nothing
	// has the file open: it may be in neither place by the time it is moved.
	Beside bool `json:"beside,omitzero"`
}

// errServiceSwitchHalf is a switch that could neither finish nor be taken
// back, as where the files' disk went meanwhile: its note stays, and the
// service with it, until a start can do either.
var errServiceSwitchHalf = errors.New("the restore stopped halfway and couldn't be undone yet: the server's next start tries again " +
	"and keeps the service closed until then")

// switchServiceIn puts a service's file, copied out of a backup, and its
// files put together in its area, in place of the ones there, and says where
// those went and the step the file is at. restore is what the note keeps of
// the restore, and noted is called once the note is there. ctx gives it up
// before the switch, never in it. What isn't switched in goes.
func switchServiceIn(ctx context.Context, dataDir string, file datafiles.File, copied string, files *serviceFilesTake,
	restore serviceSwitch, noted func() error) (change *serviceSwitch, version int, err error) {
	defer func() {
		if !errors.Is(err, errServiceSwitchHalf) {
			files.drop()
			_ = datafiles.DropStagedRestore(dataDir, file)
		}
	}()
	staged, version, err := datafiles.StageRestore(ctx, dataDir, file.Service, copied)
	if err != nil {
		return nil, 0, err
	}
	if err := datafiles.Stay(ctx, dataDir, file, staged, datafiles.Staying{Alone: true, Noted: notedInPlace(dataDir)}); err != nil {
		return nil, 0, err
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	change, err = newServiceSwitch(dataDir, file, staged, files.folder())
	if err != nil {
		return nil, 0, err
	}
	change.Snapshot, change.RequestedBy, change.Made, change.At, change.CommandLine = restore.Snapshot, restore.RequestedBy, restore.Made, restore.At, restore.CommandLine
	// What another program holds is waited for before anything is switched (held_files.go).
	wait := &heldFiles{}
	err = wait.free(ctx, change.from(dataDir)...)
	wait.over()
	if err != nil {
		return nil, 0, errors.Join(err, change.dropEmptyAside(dataDir))
	}
	return change, version, change.run(dataDir, noted)
}

// newServiceSwitch lists the switch of a service's put-together file, and of
// its put-together files ("" for a service that keeps none), making the
// folders what they replace goes into.
func newServiceSwitch(dataDir string, file datafiles.File, database, files string) (_ *serviceSwitch, err error) {
	change, before := &serviceSwitch{Service: file.Service}, ""
	defer func() {
		if err != nil {
			_ = change.dropEmptyAside(dataDir)
		}
	}()
	replaced := []string{}
	for _, name := range datafiles.Sidecars(file.Name) {
		path := filepath.Join(dataDir, name)
		if _, err := os.Lstat(path); err == nil {
			replaced = append(replaced, path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	var area storedfiles.Area
	filesReplaced := []string{}
	if files != "" {
		area, _ = storedfiles.Lookup(file.Service)
		if filesReplaced, err = area.Entries(dataDir); err != nil {
			return nil, err
		}
	}
	place := func(path string) string {
		// Every path here is made from dataDir.
		relative, relErr := filepath.Rel(dataDir, path)
		err = errors.Join(err, relErr)
		return filepath.ToSlash(relative)
	}
	move := func(from, into string) {
		change.Moves = append(change.Moves, serviceSwitchMove{From: place(from), To: place(filepath.Join(into, filepath.Base(from)))})
	}
	if len(replaced)+len(filesReplaced) > 0 {
		if before, err = datafiles.AsideFolder(serviceRestoresFolder(dataDir), file.Service); err != nil {
			return nil, err
		}
		change.Before = place(before)
	}
	if len(filesReplaced) > 0 {
		aside := filepath.Join(before, filepath.FromSlash(area.Place()))
		if err := os.MkdirAll(aside, 0o700); err != nil {
			return nil, err
		}
		if tryRename(files, aside) != nil {
			_ = change.dropEmptyAside(dataDir)
			if err := os.MkdirAll(before, 0o700); err != nil {
				return nil, err
			}
			if aside, err = area.NewKept(dataDir); err != nil {
				return nil, err
			}
			change.FilesBefore = place(aside)
		}
		for _, path := range filesReplaced {
			move(path, aside)
		}
	}
	for _, path := range replaced {
		move(path, before)
		change.Moves[len(change.Moves)-1].Beside = filepath.Base(path) != file.Name
	}
	change.Moves = append(change.Moves, serviceSwitchMove{From: place(database), To: file.Name})
	if files != "" {
		entries, readErr := os.ReadDir(files)
		if readErr != nil {
			return nil, readErr
		}
		for _, entry := range entries {
			move(filepath.Join(files, entry.Name()), filepath.Dir(files))
		}
	}
	return change, err
}

// beforeIn and filesBeforeIn are the folders what the switch replaced went
// into, "" for none.
func (change *serviceSwitch) beforeIn(dataDir string) string {
	return placeIn(dataDir, change.Before)
}

func (change *serviceSwitch) filesBeforeIn(dataDir string) string {
	return placeIn(dataDir, change.FilesBefore)
}

func placeIn(dataDir, place string) string {
	if place == "" {
		return ""
	}
	return filepath.Join(dataDir, filepath.FromSlash(place))
}

// serviceSwitchWaits says whether a switch that stopped halfway has its note
// in the data folder.
func serviceSwitchWaits(dataDir string) bool {
	_, err := os.Lstat(filepath.Join(dataDir, serviceSwitchName))
	return !errors.Is(err, fs.ErrNotExist)
}

// settleServiceSwitch finishes a switch the program or the computer stopped
// in the middle of, or takes it back and says why, before any service opens
// its file; nil for no such switch.
func settleServiceSwitch(dataDir string) (*serviceSwitch, error) {
	if !serviceSwitchWaits(dataDir) {
		return nil, nil
	}
	change := &serviceSwitch{}
	if err := readRestoreFile(filepath.Join(dataDir, serviceSwitchName), change); err != nil {
		return change, fmt.Errorf("%w (its note can't be read: %w)", errServiceSwitchHalf, err)
	}
	return change, change.settle(dataDir)
}

// run makes the switch; noted is called once its note is there, from where on
// a start goes by the note alone.
func (change *serviceSwitch) run(dataDir string, noted func() error) error {
	err := writeRestoreFile(dataDir, serviceSwitchName, change)
	if err == nil && noted != nil {
		err = noted()
	}
	if err != nil {
		return errors.Join(err, dropServiceSwitchNote(dataDir), change.dropEmptyAside(dataDir))
	}
	return change.settle(dataDir)
}

// dropServiceSwitchNote lets go of the note once nothing waits on it. While
// it can't, the service stays closed: a start that went by it again would
// move the data there now.
func dropServiceSwitchNote(dataDir string) error {
	if err := errors.Join(removeIfThere(filepath.Join(dataDir, serviceSwitchName)), syncPath(dataDir)); err != nil {
		return fmt.Errorf("%w (letting go of its note: %w)", errServiceSwitchHalf, err)
	}
	return nil
}

// settle finishes a switch whose note is there, or takes it back and says
// why; one it can do neither of is errServiceSwitchHalf.
func (change *serviceSwitch) settle(dataDir string) error {
	if !change.Back {
		err := change.forward(dataDir)
		if err != nil {
			change.Back, change.Cause = true, err.Error()
			// Unwritten, a start cut off here goes forward again instead,
			// which leaves the service as whole.
			_ = writeRestoreFile(dataDir, serviceSwitchName, change)
		}
	}
	var cause error
	if change.Back {
		if err := change.back(dataDir); err != nil {
			return fmt.Errorf("%w (%s; undoing it: %w)", errServiceSwitchHalf, change.Cause, err)
		}
		cause = errors.New(change.Cause)
	} else if err := noteServiceRestore(dataDir, change.Service, change.record()); err != nil {
		// Without it nothing would say that the service's data came from a backup.
		return fmt.Errorf("%w (keeping its record: %w)", errServiceSwitchHalf, err)
	}
	if err := dropServiceSwitchNote(dataDir); err != nil {
		return errors.Join(cause, err)
	}
	if cause != nil {
		_ = change.dropEmptyAside(dataDir)
	}
	return cause
}

// record is that of a switch that was made, kept before its note goes, with
// the same moment however often a start that was cut off did it.
func (change *serviceSwitch) record() serviceRestoreRecord {
	at := change.At
	if at == 0 {
		at = time.Now().UnixMilli() // a note a version before left
	}
	return serviceRestoreRecord{Snapshot: change.Snapshot, At: at, Made: change.Made, Unaudited: true, RequestedBy: change.RequestedBy, CommandLine: change.CommandLine}
}

// forward makes each move not made yet. A move was made once something is
// where it leads: nothing was there when it was listed, or an earlier move
// takes it away.
func (change *serviceSwitch) forward(dataDir string) error {
	wait := &heldFiles{}
	defer wait.over()
	for _, move := range change.Moves {
		if err := move.make(wait, placeIn(dataDir, move.From), placeIn(dataDir, move.To)); err != nil {
			return err
		}
	}
	return change.sync(dataDir)
}

// back takes back each move that was made, the last one first.
func (change *serviceSwitch) back(dataDir string) error {
	wait := &heldFiles{}
	defer wait.over()
	for _, move := range slices.Backward(change.Moves) {
		if err := move.make(wait, placeIn(dataDir, move.To), placeIn(dataDir, move.From)); err != nil {
			return err
		}
	}
	return change.sync(dataDir)
}

// make makes a move, one way or the other, where it isn't made yet, once no
// other program holds what it moves.
func (move serviceSwitchMove) make(wait *heldFiles, from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	err := wait.rename(context.Background(), func() error { return os.Rename(from, to) })
	if move.Beside && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// sync makes the moves last: each folder something went from or into.
func (change *serviceSwitch) sync(dataDir string) error {
	folders := map[string]bool{}
	for _, move := range change.Moves {
		folders[filepath.Dir(placeIn(dataDir, move.From))], folders[filepath.Dir(placeIn(dataDir, move.To))] = true, true
	}
	failures := []error{}
	for folder := range folders {
		failures = append(failures, syncPath(folder))
	}
	return errors.Join(failures...)
}

// dropEmptyAside takes away the folders made for what a switch replaces,
// when nothing went into them: only empty folders go.
func (change *serviceSwitch) dropEmptyAside(dataDir string) error {
	failures := []error{}
	for _, folder := range []string{change.beforeIn(dataDir), change.filesBeforeIn(dataDir)} {
		if folder == "" {
			continue
		}
		folders := []string{}
		_ = filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				folders = append(folders, path)
			}
			return nil
		})
		for _, path := range slices.Backward(folders) {
			failures = append(failures, removeIfThere(path))
		}
	}
	return errors.Join(failures...)
}
