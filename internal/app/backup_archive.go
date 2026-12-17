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

	"leafen.org/leafen/internal/datafiles"
)

// A backup file is a zip of the data folder: its list first
// (datafiles.Manifest: the Leafen that made it, and each file of the data set
// with its upgrade step), then the files and a copy at one moment of each
// SQLite file, as packBackupArchive packed them (backup_archive_pack.go).

// writeVersionedBackupArchive writes the backup file from the zip at
// packedPath, which packBackupArchive packed and listed.
func writeVersionedBackupArchive(packedPath string, entries []datafiles.Entry, output io.Writer) error {
	reader, err := zip.OpenReader(packedPath)
	if err != nil {
		return err
	}
	defer reader.Close()
	manifest, err := datafiles.NewManifest(leafenReleaseVersion, entries).Encode()
	if err != nil {
		return err
	}
	writer := zip.NewWriter(output)
	manifestWriter, writeErr := writer.CreateHeader(&zip.FileHeader{Name: datafiles.ManifestPath, Method: zip.Store})
	if writeErr == nil {
		_, writeErr = manifestWriter.Write(manifest)
	}
	for _, file := range reader.File {
		if writeErr != nil {
			break
		}
		if err := validateBackupArchiveEntry(file); err != nil {
			writeErr = err
			break
		}
		if filepath.ToSlash(file.Name) == datafiles.ManifestPath {
			writeErr = errors.New("source backup contains the reserved manifest path")
			break
		}
		writeErr = writer.Copy(file)
	}
	return errors.Join(writeErr, writer.Close())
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
// checked already (readBackupArchive), under target, until ctx ends.
func extractBackupArchive(ctx context.Context, archivePath, target string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, entry := range reader.File {
		if err := extractBackupArchiveEntry(ctx, entry, target); err != nil {
			return err
		}
	}
	return nil
}

func extractBackupArchiveEntry(ctx context.Context, entry *zip.File, target string) error {
	path := filepath.Join(target, filepath.FromSlash(entry.Name))
	if !pathWithin(target, path) {
		return errors.New("backup contains an invalid path")
	}
	if entry.FileInfo().IsDir() {
		return os.MkdirAll(path, os.ModePerm)
	}
	if err := os.MkdirAll(filepath.Dir(path), os.ModePerm); err != nil {
		return err
	}
	source, err := entry.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, entry.Mode())
	if err != nil {
		return err
	}
	_, err = io.Copy(output, contextReader{ctx: ctx, source: source})
	return errors.Join(err, output.Close())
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
	reader, err := zip.OpenReader(path)
	if err != nil {
		return datafiles.Manifest{}, err
	}
	defer reader.Close()
	held := map[string]int{}
	var manifestFile *zip.File
	for _, file := range reader.File {
		if err := validateBackupArchiveEntry(file); err != nil {
			return datafiles.Manifest{}, err
		}
		name := filepath.ToSlash(file.Name)
		if isRetiredProductArchiveEntry(name) {
			return datafiles.Manifest{}, errRetiredProductData
		}
		held[name]++
		if name == datafiles.ManifestPath {
			manifestFile = file
		}
	}
	if held[datafiles.DocumentsFile] != 1 {
		return datafiles.Manifest{}, errors.New("backup must contain one root data.db")
	}
	if held[datafiles.ManifestPath] != 1 {
		return datafiles.Manifest{}, errors.New("backup must contain one Leafen format manifest")
	}
	manifest, err := readBackupManifest(manifestFile)
	if err != nil {
		return datafiles.Manifest{}, err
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
