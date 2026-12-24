package datafiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// A backup file (a zip of the data folder) carries its list at ManifestPath:
// which kind of file it is, the Leafen that made it, and each file of the
// set it holds with the upgrade step it was at. A backup made before the
// list named files holds the documents alone: whatever else it holds is
// read as none of the set's.
const (
	ManifestPath   = "leafen/backup-manifest.json"
	manifestFormat = "leafen.backup"
	// manifestDocumentsOnly is the list's first version, which named no
	// file; manifestFiles names each.
	manifestDocumentsOnly = 1
	manifestFiles         = 2
	// maxManifestBytes is the longest list read, and so the longest one
	// written (Encode): some thirty thousand files. A service may keep a
	// file for each thing it holds, so the list grows with those; the bound
	// is only there for a file that isn't a backup's list.
	maxManifestBytes = 4 << 20
)

// ErrUnsupported is a list of a kind or version this Leafen doesn't read.
var ErrUnsupported = errors.New("backup format is unsupported")

// Manifest is a backup's list.
type Manifest struct {
	Format        string `json:"format"`
	FormatVersion int    `json:"formatVersion"`
	// Release is the Leafen that made the backup.
	Release string  `json:"release,omitempty"`
	Files   []Entry `json:"files,omitempty"`
	// Made is when the backup was begun, as the zip says beside the list and
	// not in it, where an earlier Leafen would refuse it; zero from one that
	// says nothing.
	Made time.Time `json:"-"`
}

// Entry is one file a backup holds: whose, its name in the data folder, and
// the upgrade step it was at.
type Entry struct {
	Service string `json:"service"`
	Name    string `json:"name"`
	Version int    `json:"version"`
}

// NewManifest is the list of a backup a Leafen release makes, holding the
// files given, the documents' first.
func NewManifest(release string, files []Entry) Manifest {
	return Manifest{Format: manifestFormat, FormatVersion: manifestFiles, Release: release, Files: files}
}

// Encode is the list as the backup keeps it. One ReadManifest would refuse
// for its length is an error here: a backup written with it couldn't be
// restored.
func (manifest Manifest) Encode() ([]byte, error) {
	list, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	if len(list) > maxManifestBytes {
		return nil, fmt.Errorf("the backup's list of %d files is longer than a restore reads (%d MiB)", len(manifest.Files), maxManifestBytes>>20)
	}
	return list, nil
}

// DocumentsOnly says whether the backup is of the documents alone: one made
// before its list named files.
func (manifest Manifest) DocumentsOnly() bool {
	return manifest.FormatVersion == manifestDocumentsOnly
}

// Entry is the file the backup holds for a service, false when it holds
// none.
func (manifest Manifest) Entry(service string) (Entry, bool) {
	for _, entry := range manifest.Files {
		if entry.Service == service {
			return entry, true
		}
	}
	return Entry{}, false
}

// ReadManifest reads a backup's list of size bytes, refusing one that isn't
// whole or well formed. A list of another kind or version is returned with
// ErrUnsupported, for the caller to say what it is.
func ReadManifest(reader io.Reader, size uint64) (Manifest, error) {
	invalid := errors.New("backup manifest is invalid")
	if size > maxManifestBytes {
		return Manifest{}, invalid
	}
	decoder := json.NewDecoder(io.LimitReader(reader, maxManifestBytes+1))
	decoder.DisallowUnknownFields()
	var manifest Manifest
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, invalid
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return Manifest{}, invalid
	}
	switch {
	case manifest.Format != manifestFormat:
		return manifest, ErrUnsupported
	case manifest.FormatVersion == manifestDocumentsOnly:
		if manifest.Release != "" || len(manifest.Files) > 0 {
			return Manifest{}, invalid
		}
		return manifest, nil
	case manifest.FormatVersion != manifestFiles:
		return manifest, ErrUnsupported
	}
	if err := manifest.check(); err != nil {
		return Manifest{}, errors.Join(invalid, err)
	}
	return manifest, nil
}

// check refuses a list that doesn't hold the documents' file once, or names
// a file twice or one that couldn't be a service's.
func (manifest Manifest) check() error {
	documents := 0
	names, services := map[string]bool{}, map[string]bool{}
	for _, entry := range manifest.Files {
		switch {
		case entry.Version < 0:
			return fmt.Errorf("%s has no upgrade step", entry.Name)
		case entry.Service == Documents && entry.Name == DocumentsFile:
			documents++
		case entry.Service == "" || entry.Service == Documents || !ValidName(entry.Name) || entry.Name == logFile:
			return fmt.Errorf("it names a file it can't hold: %q", entry.Name)
		}
		if names[entry.Name] || services[entry.Service] {
			return fmt.Errorf("it names %q twice", entry.Name)
		}
		names[entry.Name], services[entry.Service] = true, true
	}
	if documents != 1 {
		return errors.New("it doesn't name the documents' file")
	}
	return nil
}

// CheckHeld says whether a backup holds each file its list names, once:
// held counts the backup's entries of a name at its top.
func (manifest Manifest) CheckHeld(held func(name string) int) error {
	for _, entry := range manifest.Files {
		if held(entry.Name) != 1 {
			return fmt.Errorf("backup must contain one root %s, as its list says", entry.Name)
		}
	}
	return nil
}
