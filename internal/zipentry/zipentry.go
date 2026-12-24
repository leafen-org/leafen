// Package zipentry heads the files of the zips Leafen hands a person to unpack:
// what they took from their pages, the drive, the messenger, an app, a backup.
// Every such zip gets its headers here, so that each unpacks alike wherever a
// person opens it.
//
// A header says which system it was made on, and what each file may be there.
// archive/zip says DOS unless it is told a file's mode, and the unzip a Mac
// comes with takes a DOS name for one in an old code page though it is marked
// as UTF-8: any name that isn't ASCII came out as other letters it couldn't
// write, and it stood asking for another. Made on Unix, a name is read as it is.
package zipentry

import (
	"archive/zip"
	"io"
	"io/fs"
)

const (
	// utf8Name marks a name as UTF-8.
	utf8Name = 0x800
	// version is that of zip which reads a file packed so.
	version = 20
	// Whoever unpacks a file owns it and may change it, and no file runs by itself.
	fileMode   fs.FileMode = 0o644
	folderMode             = fs.ModeDir | 0o755
)

// File heads a file under a name in UTF-8, its folders before it with "/".
func File(name string, method uint16) *zip.FileHeader {
	header := &zip.FileHeader{Name: name, Method: method, Flags: utf8Name}
	header.SetMode(fileMode)
	return header
}

// Folder heads a folder, whose name ends with "/".
func Folder(name string) *zip.FileHeader {
	header := &zip.FileHeader{Name: name, Method: zip.Store, Flags: utf8Name}
	header.SetMode(folderMode)
	return header
}

// Packed heads a file handed over packed already (zip.Writer.CreateRaw), for
// which archive/zip fills in nothing.
func Packed(name string, method uint16) *zip.FileHeader {
	header := File(name, method)
	header.CreatorVersion |= version
	header.ReaderVersion = version
	return header
}

// Create adds a file with no time of its own, packed as it is written.
func Create(archive *zip.Writer, name string) (io.Writer, error) {
	return archive.CreateHeader(File(name, zip.Deflate))
}
