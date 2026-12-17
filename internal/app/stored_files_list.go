package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/storedfiles"
)

// listStoredFiles names the bytes the large-file folder keeps under prefix,
// as the services' clean-up walks an area a folder at a time: the folder's
// files read once from the data folder's storage, each with the size and
// time its own entry gives. The store's own list walked the folder again
// from its start for every thousand files it named, and opened the file of
// attributes kept beside each one it passed — a clean-up's reads grew with
// the square of a folder's files, and on a disk that seeks, an hour's turn
// came while the last one still ran.
func listStoredFiles(ctx context.Context, app core.App, prefix string) ([]storedfiles.Info, error) {
	root := filepath.Join(app.DataDir(), storedfiles.Folder)
	folder := filepath.Join(root, filepath.FromSlash(strings.TrimSuffix(prefix, "/")))
	infos := []storedfiles.Info{}
	err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		// The store's file of a file's attributes sits beside it.
		if entry.IsDir() || strings.HasSuffix(entry.Name(), storedFileAttributesSuffix) {
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			// Let go of since the folder was read.
			return nil
		}
		if err != nil {
			return err
		}
		key, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		infos = append(infos, storedfiles.Info{Key: filepath.ToSlash(key), Size: info.Size(), Modified: info.ModTime()})
		return nil
	})
	return infos, err
}

// storedFileAttributesSuffix ends the name of the file of attributes the
// store keeps beside each file it writes.
const storedFileAttributesSuffix = ".attrs"
