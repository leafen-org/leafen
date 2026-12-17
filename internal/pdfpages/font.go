package pdfpages

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

// fontFolder is a disk with one file on it: the font the sandbox finds where
// it looks for a computer's fonts.
type fontFolder struct {
	name string
	data []byte
}

func (folder fontFolder) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == folder.name {
		return &fontFile{info: fontInfo{path.Base(name), int64(len(folder.data)), false}, Reader: bytes.NewReader(folder.data)}, nil
	}
	rest := folder.name
	if name != "." {
		var within bool
		if rest, within = strings.CutPrefix(folder.name, name+"/"); !within {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
	}
	next, deeper, isFolder := strings.Cut(rest, "/")
	_ = deeper
	entry := fontInfo{next, 0, isFolder}
	if !isFolder {
		entry.size = int64(len(folder.data))
	}
	return &fontFile{info: fontInfo{path.Base(name), 0, true}, Reader: bytes.NewReader(nil), entries: []fs.DirEntry{fs.FileInfoToDirEntry(entry)}}, nil
}

type fontFile struct {
	*bytes.Reader
	info    fontInfo
	entries []fs.DirEntry
}

func (file *fontFile) Stat() (fs.FileInfo, error) { return file.info, nil }
func (file *fontFile) Close() error               { return nil }

func (file *fontFile) ReadDir(count int) ([]fs.DirEntry, error) {
	left := file.entries
	file.entries = nil
	if count > 0 && len(left) == 0 {
		return nil, io.EOF
	}
	return left, nil
}

type fontInfo struct {
	name   string
	size   int64
	folder bool
}

func (info fontInfo) Name() string       { return info.name }
func (info fontInfo) Size() int64        { return info.size }
func (info fontInfo) ModTime() time.Time { return time.Time{} }
func (info fontInfo) IsDir() bool        { return info.folder }
func (info fontInfo) Sys() any           { return nil }
func (info fontInfo) Mode() fs.FileMode {
	if info.folder {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
