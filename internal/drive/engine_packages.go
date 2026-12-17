package drive

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	hwpviewer "leafen.org/leafen/builtin-apps/hwp-viewer"
	officeeditor "leafen.org/leafen/catalog-apps/office-editor"
	"leafen.org/leafen/internal/app/documentpreview"
	"leafen.org/leafen/internal/drive/guarded"
)

// The office's engines are its own, in the program as the office is: Craft
// (WordCraft, GridCraft, DeckCraft) for Word, Excel and PowerPoint files and
// rhwp for Hangul's, each a package of files — a screen that speaks the app
// SDK's file opening, the engines it draws with and the blank documents a
// new file starts as. Nobody installs, removes or turns them off: they come
// with the office, on every server and in every build, the desktop app's and
// one without the app platform among them, and the office serves them from
// here alone — to its own screens, to the drive's open and preview, and to a
// page's file it opens (FileOpeners).

// enginePackage is one of the office's packages as it serves it.
type enginePackage struct {
	// Version is the package's version, as its manifest names it.
	Version string
	// Hash names the package's files: it changes whenever any of them
	// does, so an address that names it can be kept by a browser for good.
	Hash string
	// Files are its files at the paths the package gives them, read-only.
	Files fs.FS
}

// engines are the office's packages by the name its screens ask for, each
// read once, as it is first asked for (or as the office's routes are made,
// warmEngines).
var engines = map[string]func() (enginePackage, error){
	"office": sync.OnceValues(func() (enginePackage, error) { return readEnginePackage(craftFiles()) }),
	"hwp":    sync.OnceValues(func() (enginePackage, error) { return readEnginePackage(hwpFiles()) }),
}

// hwpFiles are the Hangul package's files, its own folder's
// (builtin-apps/hwp-viewer).
func hwpFiles() fs.FS { return hwpviewer.Files }

// warmEngines reads the packages behind the server's start: their hashes go
// through every file, tens of megabytes, which a screen's first ask then
// doesn't wait for.
func warmEngines() {
	for name, read := range engines {
		guarded.Go("reading the office's "+name+" engines", func() { _, _ = read() })
	}
}

// engineAddressKind starts what a package's hash is made of.
const engineAddressKind = "leafen office engine package 1"

// readEnginePackage reads a package's version and names its files.
func readEnginePackage(files fs.FS) (enginePackage, error) {
	manifest := struct {
		Version string `json:"version"`
	}{}
	raw, err := fs.ReadFile(files, "leafen-app.json")
	if err == nil {
		err = json.Unmarshal(raw, &manifest)
	}
	if err != nil {
		return enginePackage{}, fmt.Errorf("the office's engine package's manifest: %w", err)
	}
	whole := sha256.New()
	// Named apart from the addresses the same files had as an installed app's
	// package, whose answers browsers keep for a year with the headers they
	// came with then: a page that frames the package's screens now must not
	// meet one kept without their policy (enginePagePolicy).
	fmt.Fprintf(whole, "%s\n", engineAddressKind)
	err = fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		file, err := files.Open(name)
		if err != nil {
			return err
		}
		defer file.Close()
		one := sha256.New()
		if _, err := io.Copy(one, file); err != nil {
			return err
		}
		fmt.Fprintf(whole, "%s\x00%x\n", name, one.Sum(nil))
		return nil
	})
	if err != nil {
		return enginePackage{}, fmt.Errorf("the office's engine package's files: %w", err)
	}
	return enginePackage{Version: manifest.Version, Hash: hex.EncodeToString(whole.Sum(nil)), Files: files}, nil
}

// craftFiles are the Word, Excel and PowerPoint package's files: the
// package's own folder (catalog-apps/office-editor) with the file preview's
// light view beside its screen — the files named light* and the engines in
// vendor/ — which it reads a file with where it doesn't edit it, and which
// the program keeps once, for the documents' preview too.
func craftFiles() fs.FS {
	mounted := mountedFiles{base: officeeditor.Files, files: map[string]string{}, folders: map[string]bool{}}
	// The embedded files can't fail to walk: Go put them there.
	_ = fs.WalkDir(documentpreview.Files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if (strings.HasPrefix(name, "light") && !strings.Contains(name, "/")) || strings.HasPrefix(name, "vendor/") {
			mounted.add("ui/"+name, documentpreview.Files, name)
		}
		return nil
	})
	return mounted
}

// mountedFiles is a package's own files with others' at names of their own
// in it, and the folders that hold them; a name the package has stays its
// own.
type mountedFiles struct {
	base    fs.FS
	files   map[string]string
	from    fs.FS
	folders map[string]bool
}

func (m *mountedFiles) add(full string, from fs.FS, name string) {
	if _, err := fs.Stat(m.base, full); err == nil {
		return
	}
	m.from, m.files[full] = from, name
	for folder := path.Dir(full); folder != "."; folder = path.Dir(folder) {
		m.folders[folder] = true
	}
}

func (m mountedFiles) Open(name string) (fs.File, error) {
	if from, ok := m.files[name]; ok {
		return m.from.Open(from)
	}
	if _, err := fs.Stat(m.base, name); err != nil && m.folders[name] {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return m.base.Open(name)
}

func (m mountedFiles) Stat(name string) (fs.FileInfo, error) {
	if from, ok := m.files[name]; ok {
		return fs.Stat(m.from, from)
	}
	info, err := fs.Stat(m.base, name)
	if err != nil && m.folders[name] {
		return mountedFolder(path.Base(name)), nil
	}
	return info, err
}

// ReadDir lists a folder's own entries with the files and folders mounted in it.
func (m mountedFiles) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(m.base, name)
	if err != nil && !m.folders[name] {
		return entries, err
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		seen[entry.Name()] = true
	}
	for full, from := range m.files {
		if path.Dir(full) != name || seen[path.Base(full)] {
			continue
		}
		info, err := fs.Stat(m.from, from)
		if err != nil {
			return nil, err
		}
		seen[path.Base(full)] = true
		entries = append(entries, fs.FileInfoToDirEntry(info))
	}
	for folder := range m.folders {
		if path.Dir(folder) == name && !seen[path.Base(folder)] {
			seen[path.Base(folder)] = true
			entries = append(entries, fs.FileInfoToDirEntry(mountedFolder(path.Base(folder))))
		}
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

// mountedFolder is a folder that holds only mounted files.
type mountedFolder string

func (f mountedFolder) Name() string       { return string(f) }
func (f mountedFolder) Size() int64        { return 0 }
func (f mountedFolder) Mode() fs.FileMode  { return fs.ModeDir | 0o555 }
func (f mountedFolder) ModTime() time.Time { return time.Time{} }
func (f mountedFolder) IsDir() bool        { return true }
func (f mountedFolder) Sys() any           { return nil }
