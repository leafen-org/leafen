package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// What is in a copy of the data folder, one rule for a backup file
// (backup_archive_pack.go), a folder snapshot and the replica
// (scheduled_backup_snapshot_files.go): the folder's files but the top-level
// entries each leaves out, a photo's smaller previews, which are made again
// from the photo when next shown, what is still being written
// (data_folder_unfinished.go), and what a disk mounted in the folder keeps at
// its top for itself (diskOwnEntry).
//
// The folder may reach over more than one disk: where a disk filled up, its
// large-file folder was moved to another and linked from here, or the data
// folder itself is such a link. The server reads through the link, so a copy
// does too, and holds what it leads to as the folder it stands for. Passed
// over, every file behind it was missing from a backup that said it went
// well. A link that leads nowhere — its disk isn't connected — stops the
// copy, which says which one, as does anything else whose content can't be
// told; a socket, a pipe or a device has none to keep. (The point an upgrade
// can go back to stays on this computer, so it links what is linked:
// schema_migration_recovery_folder.go.)

// dataFolderWalk goes through a data folder's files for a copy of it.
type dataFolderWalk struct {
	// leavesOut says which top-level entries the copy doesn't hold.
	leavesOut func(top string) bool
	// keep is given each file: where it is, its place in the data folder with
	// "/" between its parts, and its entry — for a linked file, that of the
	// file the link leads to.
	keep func(path, name string, entry fs.DirEntry) error
}

// errDataFolderLinkAway is a link in the data folder that leads nowhere now,
// or the data folder itself gone.
var errDataFolderLinkAway = errors.New("the folder or file it stands for isn't there now (is its disk connected?), so a copy would be missing files")

// walk goes through the files of the data folder at root.
func (walk dataFolderWalk) walk(ctx context.Context, root string) error {
	return walk.through(ctx, root, "", nil)
}

// walkTop goes through one top-level entry of it, if it is there.
func (walk dataFolderWalk) walkTop(ctx context.Context, root, top string) error {
	folder, err := os.Stat(root)
	if err != nil {
		return err
	}
	path := filepath.Join(root, top)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return walk.entry(ctx, path, top, fs.FileInfoToDirEntry(info), []fs.FileInfo{folder})
}

// entry goes through one entry, behind the links in behind, the data folder
// itself the first of them.
func (walk dataFolderWalk) entry(ctx context.Context, path, name string, entry fs.DirEntry, behind []fs.FileInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !strings.Contains(name, "/") && walk.leavesOut(name) || dataFolderUnfinished(path, name) || entry.IsDir() && diskOwnEntry(entry.Name()) {
		return nil
	}
	mode := entry.Type()
	// A link, or on Windows another disk's folder joined here, which Go
	// gives as irregular and no folder.
	if mode&fs.ModeSymlink != 0 || mode&(fs.ModeIrregular|fs.ModeDir) == fs.ModeIrregular {
		leads, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("%s: %w", path, errDataFolderLinkAway)
		case err != nil:
			return err
		case leads.IsDir():
			if strings.HasPrefix(entry.Name(), productFilePreviewFolderPrefix) {
				return nil
			}
			return walk.through(ctx, path, name, behind)
		}
		entry, mode = fs.FileInfoToDirEntry(leads), leads.Mode().Type()
	}
	switch {
	case mode.IsDir():
		if strings.HasPrefix(entry.Name(), productFilePreviewFolderPrefix) {
			return nil
		}
		return walk.folder(ctx, path, name, behind)
	case mode.IsRegular():
		return walk.keep(path, name, entry)
	case mode&(fs.ModeSocket|fs.ModeNamedPipe|fs.ModeDevice) != 0:
		return nil
	}
	return fmt.Errorf("%s is neither a file nor a folder Leafen can read, so a copy can't hold it", path)
}

// folder goes through a folder's entries. One gone since it was listed holds
// nothing.
func (walk dataFolderWalk) folder(ctx context.Context, path, name string, behind []fs.FileInfo) error {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if name != "" {
		name += "/"
	}
	for _, entry := range entries {
		if err := walk.entry(ctx, filepath.Join(path, entry.Name()), name+entry.Name(), entry, behind); err != nil {
			return err
		}
	}
	return nil
}

// through goes through the folder a link leads to, or the data folder. What
// it leads to must be there still once it is read: files that went with
// their disk while it was read aren't files someone deleted.
func (walk dataFolderWalk) through(ctx context.Context, path, name string, behind []fs.FileInfo) error {
	leads, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: %w", path, errDataFolderLinkAway)
	}
	if err != nil {
		return err
	}
	if slices.ContainsFunc(behind, func(above fs.FileInfo) bool { return os.SameFile(above, leads) }) {
		return fmt.Errorf("%s links back to a folder it is in, so a copy of it would have no end", path)
	}
	if err := walk.folder(ctx, path, name, append(slices.Clone(behind), leads)); err != nil {
		return err
	}
	if still, err := os.Stat(path); err != nil || !os.SameFile(still, leads) {
		return fmt.Errorf("%s: %w", path, errDataFolderLinkAway)
	}
	return nil
}
