package app

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/zipentry"
)

// A backup file is a zip of the data folder: its list first
// (datafiles.Manifest: the Leafen that made it, and each file of the data set
// with its upgrade step), then the files and a copy at one moment of each
// SQLite file, as packBackupArchive packed them (backup_archive_pack.go).

// writeVersionedBackupArchive writes the backup file from the zip at
// packedPath, which packBackupArchive packed and listed from the moment made,
// the time the zip gives its list.
func writeVersionedBackupArchive(packedPath string, entries []datafiles.Entry, made time.Time, output io.Writer) error {
	manifest, err := datafiles.NewManifest(leafenReleaseVersion, entries).Encode()
	if err != nil {
		return err
	}
	writer, err := newBackupZipWriter(output, filepath.Dir(packedPath))
	if err != nil {
		return err
	}
	defer writer.drop()
	manifestHeader := zipentry.File(datafiles.ManifestPath, zip.Store)
	manifestHeader.Modified = made.UTC()
	manifestWriter, err := writer.create(manifestHeader)
	if err != nil {
		return err
	}
	if _, err := manifestWriter.Write(manifest); err != nil {
		return err
	}
	if err := eachBackupZipFile(packedPath, func(file *zip.File) error {
		if err := validateBackupArchiveEntry(file); err != nil {
			return err
		}
		if filepath.ToSlash(file.Name) == datafiles.ManifestPath {
			return errors.New("source backup contains the reserved manifest path")
		}
		return writer.copy(file)
	}); err != nil {
		return err
	}
	return writer.close()
}

// contextWriter writes until ctx ends.
type contextWriter struct {
	ctx    context.Context
	target io.Writer
}

func (writer contextWriter) Write(buffer []byte) (int, error) {
	if err := writer.ctx.Err(); err != nil {
		return 0, err
	}
	return writer.target.Write(buffer)
}

// extractBackupArchive puts a backup file's folders and files, its entries
// checked already (readBackupArchive), under target, until ctx ends, and has
// the disk hold the stored files (restoredFiles).
func extractBackupArchive(ctx context.Context, archivePath, target string) error {
	progress, files, bytes := backupProgressFrom(ctx), 0, int64(0)
	if err := eachBackupZipFile(archivePath, func(entry *zip.File) error {
		if !entry.FileInfo().IsDir() {
			files, bytes = files+1, bytes+int64(entry.UncompressedSize64)
		}
		return ctx.Err()
	}); err != nil {
		return err
	}
	progress.step(backupProgressStepFiles, bytes, files)
	stored := restoredStoredFiles(target)
	defer stored.close()
	if err := eachBackupZipFile(archivePath, func(entry *zip.File) error {
		return extractBackupArchiveEntry(ctx, entry, target, stored, progress)
	}); err != nil {
		return err
	}
	return stored.finish()
}

func extractBackupArchiveEntry(ctx context.Context, entry *zip.File, target string, stored *restoredFiles, progress *backupProgress) error {
	path := filepath.Join(target, filepath.FromSlash(entry.Name))
	if !pathWithin(target, path) {
		return errors.New("backup contains an invalid path")
	}
	if entry.FileInfo().IsDir() {
		if path != stored.folder && pathWithin(stored.folder, path) {
			return stored.makeFolder(path)
		}
		return os.MkdirAll(path, 0o700)
	}
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	err = stored.putInDataFolder(target, entry.Name, int64(entry.UncompressedSize64), func(path string) error {
		output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, entry.Mode())
		if err != nil {
			return err
		}
		_, err = io.Copy(output, progress.reader(pacedRestoredFile(contextReader{ctx: ctx, source: source}, path)))
		return errors.Join(err, output.Close())
	})
	if err != nil {
		return err
	}
	progress.done(0, 1)
	return nil
}

// serviceDataFileEntry says whether a top-level entry of the data folder is
// a service's file or one kept beside it.
func serviceDataFileEntry(entry string) bool {
	for _, file := range datafiles.Services() {
		if slices.Contains(datafiles.Sidecars(file.Name), entry) {
			return true
		}
	}
	return false
}

// validateBackupArchive checks a backup file whole.
func validateBackupArchive(path string) error {
	_, err := readBackupArchive(path)
	return err
}

// readBackupArchive checks a backup file whole and reads its list: one root
// data.db, the list once, and each file the list names once.
func readBackupArchive(path string) (datafiles.Manifest, error) {
	// The names counted are those a list may name: what lies at the top.
	held := map[string]int{}
	var manifest datafiles.Manifest
	var manifestErr error
	if err := eachBackupZipFile(path, func(file *zip.File) error {
		if err := validateBackupArchiveEntry(file); err != nil {
			return err
		}
		name := filepath.ToSlash(file.Name)
		if isRetiredProductArchiveEntry(name) {
			return errRetiredProductData
		}
		if !strings.Contains(name, "/") || name == datafiles.ManifestPath {
			held[name]++
		}
		if name == datafiles.ManifestPath {
			manifest, manifestErr = readBackupManifest(file)
		}
		return nil
	}); err != nil {
		return datafiles.Manifest{}, err
	}
	if held[datafiles.DocumentsFile] != 1 {
		return datafiles.Manifest{}, errors.New("backup must contain one root data.db")
	}
	if held[datafiles.ManifestPath] != 1 {
		return datafiles.Manifest{}, errors.New("backup must contain one Leafen format manifest")
	}
	if manifestErr != nil {
		return datafiles.Manifest{}, manifestErr
	}
	return manifest, manifest.CheckHeld(func(name string) int { return held[name] })
}

func validateBackupArchiveEntry(file *zip.File) error {
	name := filepath.ToSlash(file.Name)
	if strings.Contains(file.Name, `\`) || filepath.IsAbs(file.Name) || strings.HasPrefix(name, "../") || strings.Contains(name, "/../") {
		return errors.New("backup contains an invalid path")
	}
	if !file.FileInfo().IsDir() && !file.FileInfo().Mode().IsRegular() {
		return errors.New("backup contains an unsupported entry")
	}
	return nil
}

func readBackupManifest(file *zip.File) (datafiles.Manifest, error) {
	if file == nil || file.FileInfo().IsDir() {
		return datafiles.Manifest{}, errors.New("backup manifest is invalid")
	}
	reader, err := file.Open()
	if err != nil {
		return datafiles.Manifest{}, errors.New("backup manifest is invalid")
	}
	defer reader.Close()
	manifest, err := datafiles.ReadManifest(reader, file.UncompressedSize64)
	if isRetiredProductFormat(manifest.Format) {
		return datafiles.Manifest{}, errRetiredProductData
	}
	// A zip that gives its list no time reads as 1979.
	if file.Modified.Year() >= 1980 {
		manifest.Made = file.Modified
	}
	return manifest, err
}

// dropUnlistedDataFiles takes out of a restored data folder what of the
// services' files its backup's list doesn't name — all of it from a backup
// of the documents alone — and what SQLite and the replica kept beside them.
func dropUnlistedDataFiles(root string, manifest datafiles.Manifest) error {
	removals := []error{}
	for _, file := range datafiles.Services() {
		names := datafiles.Sidecars(file.Name)
		if _, listed := manifest.Entry(file.Service); listed && !manifest.DocumentsOnly() {
			names = names[1:]
		}
		for _, name := range names {
			if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
				removals = append(removals, err)
			}
		}
	}
	return errors.Join(removals...)
}
