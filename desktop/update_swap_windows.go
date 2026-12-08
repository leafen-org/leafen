//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// How the Windows zip's version switch (update_helper.go) puts the new
// program in the old one's place: file by file inside its folder, not the
// folder as a whole. Windows won't rename a folder a program has open — a
// terminal whose current folder it is, a file in it a scanner is reading —,
// and the folder's parent may not be this user's to change; a file a program
// runs from can still be renamed. The new version's files come into the
// folder first (.leafen-new), while the old app is whole; then each new file
// takes its name in one step, the old one kept in .leafen-old (replaceName),
// the program last; the old files leave last. Files of the person's own
// beside the program are neither moved nor kept.

const (
	updateSwapNew = ".leafen-new"
	updateSwapOld = ".leafen-old"
	// updateSwapNames, among the old files, names the files the switch
	// brought, so a switch back knows the new version's own.
	updateSwapNames = ".leafen-names.json"
	// A file a scanner or indexer holds for a moment is tried again.
	updateRenameWait = 10 * time.Second
)

// swapInto puts incoming's files in target in place of those of the same
// names and moves those to outgoing, with the list of the files it brought.
// When a step fails, what was swapped stays as it is for undoSwap.
func swapInto(target, incoming, outgoing string) error {
	coming, going := filepath.Join(target, updateSwapNew), filepath.Join(target, updateSwapOld)
	_ = os.RemoveAll(coming)
	_ = os.RemoveAll(going)
	if err := moveAside(incoming, coming); err != nil {
		return err
	}
	names, err := swapNames(coming)
	if err == nil && len(names) == 0 {
		err = errors.New("the new version's folder is empty")
	}
	if err == nil {
		err = os.MkdirAll(going, 0o700)
	}
	if err == nil {
		err = writeJSON(filepath.Join(going, updateSwapNames), names)
	}
	if err != nil {
		_ = os.RemoveAll(going)
		_ = moveAside(coming, incoming)
		return err
	}
	for _, name := range names {
		if err := replaceName(target, coming, going, name); err != nil {
			return err
		}
	}
	_ = os.Remove(coming)
	return moveAside(going, outgoing)
}

// swapNames lists the files a switch brings from a folder, the program last:
// a switch cut off partway leaves the folder running the version whose
// program it holds, which is the old one until the very last step.
func swapNames(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	program := ""
	for _, entry := range entries {
		switch {
		case entry.Name() == updateSwapNames:
		case strings.EqualFold(entry.Name(), desktopProgram+".exe"):
			program = entry.Name()
		default:
			names = append(names, entry.Name())
		}
	}
	if program != "" {
		names = append(names, program)
	}
	return names, nil
}

// replaceName puts the file of a name in coming in target, in place of the
// one there, which goes to going. A file is replaced in one step: the old one
// is first linked into going, then the new one renamed over it, so the name
// never stands empty and a power cut at any moment leaves a whole file under
// it. On a disk without hard links, or over a program Windows still runs
// (which can be renamed but not replaced), it takes two renames.
func replaceName(target, coming, going, name string) error {
	path, fresh, kept := filepath.Join(target, name), filepath.Join(coming, name), filepath.Join(going, name)
	info, err := os.Lstat(path)
	if err != nil {
		return renameSoon(fresh, path)
	}
	if info.Mode().IsRegular() && os.Link(path, kept) == nil {
		if os.Rename(fresh, path) == nil {
			return nil
		}
		_ = os.Remove(kept)
	}
	if err := renameSoon(path, kept); err != nil {
		return err
	}
	return renameSoon(fresh, path)
}

// undoSwap puts the old files back after swapInto failed partway, and the
// new ones back into incoming.
func undoSwap(target, incoming string) {
	coming, going := filepath.Join(target, updateSwapNew), filepath.Join(target, updateSwapOld)
	names := []string{}
	if !readJSON(filepath.Join(going, updateSwapNames), &names) {
		if _, err := os.Stat(coming); err == nil {
			_ = moveAside(coming, incoming)
		}
		_ = os.RemoveAll(going)
		return
	}
	_ = os.MkdirAll(coming, 0o700)
	for _, name := range names {
		path, fresh, kept := filepath.Join(target, name), filepath.Join(coming, name), filepath.Join(going, name)
		keptInfo, keptErr := os.Lstat(kept)
		pathInfo, pathErr := os.Lstat(path)
		if keptErr == nil && pathErr == nil && os.SameFile(keptInfo, pathInfo) {
			// Linked, not yet replaced: the old file is still in place.
			_ = os.Remove(kept)
			continue
		}
		// A name whose new file is no longer among the coming ones holds it.
		if _, err := os.Lstat(fresh); err != nil && pathErr == nil {
			_ = renameSoon(path, fresh)
		}
		if keptErr == nil {
			_ = renameSoon(kept, path)
		}
	}
	_ = moveAside(coming, incoming)
	// The list goes, and the folder with it once every old file is back.
	_ = os.Remove(filepath.Join(going, updateSwapNames))
	_ = os.Remove(going)
}

// restoreApp puts the old files kept in old back in target the way swapInto
// put the new ones in, each name replaced in one step; the files the new
// version brought go to aside. It goes on past a file it can't put back, so
// as much of the old version as it can comes back.
func restoreApp(target, old, aside string) error {
	brought := []string{}
	if !readJSON(filepath.Join(old, updateSwapNames), &brought) {
		return errors.New("the old version's files aren't whole")
	}
	coming, going := filepath.Join(target, updateSwapNew), filepath.Join(target, updateSwapOld)
	_ = os.RemoveAll(coming)
	_ = os.RemoveAll(going)
	if err := moveAside(old, coming); err != nil {
		return err
	}
	names, err := swapNames(coming)
	if err == nil {
		err = os.MkdirAll(going, 0o700)
	}
	if err != nil {
		return err
	}
	var failed error
	back := map[string]bool{}
	for _, name := range names {
		back[strings.ToLower(name)] = true
		if err := replaceName(target, coming, going, name); err != nil {
			failed = err
		}
	}
	// What only the new version brought goes aside too.
	for _, name := range brought {
		path := filepath.Join(target, name)
		if _, err := os.Lstat(path); err == nil && !back[strings.ToLower(name)] {
			if err := renameSoon(path, filepath.Join(going, name)); err != nil {
				failed = err
			}
		}
	}
	if failed == nil {
		_ = os.RemoveAll(coming)
	}
	if err := moveAside(going, aside); err != nil && failed == nil {
		failed = err
	}
	return failed
}

// clearSwapLeftovers clears what a switch cut off before its end left in
// the app's folder, once no switch is under way: an old file moved aside
// whose name nothing took comes back, so the folder is never left without
// one, and the rest goes.
func clearSwapLeftovers(target string) {
	going := filepath.Join(target, updateSwapOld)
	if entries, err := os.ReadDir(going); err == nil {
		for _, entry := range entries {
			path := filepath.Join(target, entry.Name())
			if _, err := os.Lstat(path); entry.Name() != updateSwapNames && errors.Is(err, os.ErrNotExist) {
				_ = os.Rename(filepath.Join(going, entry.Name()), path)
			}
		}
	}
	_ = os.RemoveAll(going)
	_ = os.RemoveAll(filepath.Join(target, updateSwapNew))
}

// renameSoon renames a file or folder, trying again for a moment while
// another program holds it (a virus scanner reading a new program).
func renameSoon(from, to string) error {
	deadline := time.Now().Add(updateRenameWait)
	for {
		err := os.Rename(from, to)
		if err == nil || time.Now().After(deadline) ||
			!(errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// cloneOrCopy copies a file or folder file by file: NTFS has no clones.
func cloneOrCopy(from, to string) error {
	if err := copyTree(from, to); err != nil {
		_ = os.RemoveAll(to)
		return err
	}
	return nil
}

// keepCopyOf makes the switch's copy outside the data folder (update_copy.go)
// of its data copy beside the updates as hard links where the two are on
// one disk: the data copy is never changed in place — it is only read, moved
// back whole, or removed —, so the second copy costs no time or room, and
// it stays when the data folder with the first one is removed. On another
// disk it is copied.
func keepCopyOf(kept, into string) error {
	err := filepath.WalkDir(kept, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(kept, path)
		if err != nil {
			return err
		}
		target := filepath.Join(into, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return os.Link(path, target)
	})
	if err == nil {
		return nil
	}
	_ = os.RemoveAll(into)
	return cloneOrCopy(kept, into)
}
