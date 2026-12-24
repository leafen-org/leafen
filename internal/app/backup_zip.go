package app

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// A backup file is a zip of every file of the data folder, half a million of
// them on a large server, and a zip ends with a list of all it holds. The
// standard library's writer and reader hold that list whole, some four hundred
// bytes a file: the command that makes a backup ran out of memory on a small
// server. So a backup is written a part at a time, each part's list put by
// beside it on the disk until the end (backupZipWriter), and read a part of
// the list at a time (backup_zip_read.go). What is written is an ordinary zip:
// the standard library writes each file and its place in the list, and reads
// them back.

// backupZipPart is how many files are held at once.
const backupZipPart = 1000

const (
	zipEndBytes          = 22
	zip64EndBytes        = 56
	zip64LocatorBytes    = 20
	zip64EndSignature    = 0x06064b50
	zip64LocatorSign     = 0x07064b50
	zipEndSignature      = 0x06054b50
	zipListedSignature   = 0x02014b50
	zipListedHeaderBytes = 46
	zipVersion45         = 45
)

// backupZipWriter writes a zip onto out, its list waiting in a file in folder.
type backupZipWriter struct {
	out  *offsetWriter
	part *zip.Writer
	// to is where the part's writer writes: out, or its list as it ends.
	to    io.Writer
	files int
	list  *os.File
	// listed and listBytes are the files in the list and its length.
	listed, listBytes uint64
	// deflate compresses one file after another: each file's own would be a
	// megabyte to make and let go of, for one of a few bytes too.
	deflate *flate.Writer
}

// offsetWriter counts what was written.
type offsetWriter struct {
	io.Writer
	at int64
}

func (writer *offsetWriter) Write(data []byte) (int, error) {
	written, err := writer.Writer.Write(data)
	writer.at += int64(written)
	return written, err
}

// newBackupZipWriter begins a zip; its caller drops it. The folder may be the
// one a backup is written in, which knows the list by its name (prepareStaging).
func newBackupZipWriter(out io.Writer, folder string) (*backupZipWriter, error) {
	list, err := os.CreateTemp(folder, backupListTemporaryPattern)
	if err != nil {
		return nil, err
	}
	return &backupZipWriter{out: &offsetWriter{Writer: out}, list: list}, nil
}

// drop lets go of the list kept beside it.
func (writer *backupZipWriter) drop() {
	_ = writer.list.Close()
	_ = os.Remove(writer.list.Name())
}

// next is the writer of the part the next file goes into.
func (writer *backupZipWriter) next() (*zip.Writer, error) {
	if writer.files >= backupZipPart {
		if err := writer.endPart(); err != nil {
			return nil, err
		}
	}
	if writer.part == nil {
		writer.to = writer.out
		writer.part = zip.NewWriter(writerFunc(func(data []byte) (int, error) { return writer.to.Write(data) }))
		writer.part.SetOffset(writer.out.at)
		writer.part.RegisterCompressor(zip.Deflate, writer.compress)
	}
	writer.files++
	return writer.part, nil
}

type writerFunc func([]byte) (int, error)

func (write writerFunc) Write(data []byte) (int, error) { return write(data) }

// compress is the zip's compressor onto out, the file before it whole.
func (writer *backupZipWriter) compress(out io.Writer) (io.WriteCloser, error) {
	if writer.deflate != nil {
		writer.deflate.Reset(out)
		return writer.deflate, nil
	}
	var err error
	writer.deflate, err = flate.NewWriter(out, flate.BestSpeed)
	return writer.deflate, err
}

func (writer *backupZipWriter) create(header *zip.FileHeader) (io.Writer, error) {
	part, err := writer.next()
	if err != nil {
		return nil, err
	}
	return part.CreateHeader(header)
}

// copy puts a file of another zip in as it is there, compressed.
func (writer *backupZipWriter) copy(file *zip.File) error {
	part, err := writer.next()
	if err != nil {
		return err
	}
	return part.Copy(file)
}

// endPart ends the part's last file and puts the part's list by. Closed, a
// part writes what is left of its last file, its list, and the end of a zip:
// where the list begins in all of it, the end says.
func (writer *backupZipWriter) endPart() error {
	if writer.part == nil {
		return nil
	}
	if err := writer.part.Flush(); err != nil {
		return err
	}
	rest := &bytes.Buffer{}
	writer.to = rest
	if err := writer.part.Close(); err != nil {
		return err
	}
	end, err := readZipEnd(rest.Bytes(), writer.out.at)
	if err != nil {
		return err
	}
	begins := end.listAt - writer.out.at
	if begins < 0 || begins+end.listBytes > int64(rest.Len()) || end.listed != uint64(writer.files) {
		return errors.New("a part of the backup's zip ended otherwise than it was written")
	}
	list := rest.Bytes()[begins : begins+end.listBytes]
	if _, err := writer.list.Write(list); err != nil {
		return err
	}
	if _, err := writer.out.Write(rest.Bytes()[:begins]); err != nil {
		return err
	}
	writer.listed, writer.listBytes = writer.listed+uint64(writer.files), writer.listBytes+uint64(len(list))
	writer.part, writer.files = nil, 0
	return nil
}

// close writes the list and the zip's end.
func (writer *backupZipWriter) close() error {
	if err := writer.endPart(); err != nil {
		return err
	}
	if _, err := writer.list.Seek(0, io.SeekStart); err != nil {
		return err
	}
	listAt := writer.out.at
	if _, err := io.Copy(writer.out, writer.list); err != nil {
		return err
	}
	_, err := writer.out.Write(zipEndOf(writer.listed, writer.listBytes, uint64(listAt), uint64(writer.out.at), false))
	return err
}

// zipEndOf is the end, at an offset, of a zip whose list of so many files, so
// long, begins at listAt; its 64-bit form goes before it where a number
// doesn't fit, or always.
func zipEndOf(listed, listBytes, listAt, at uint64, always bool) []byte {
	const most16, most32 = 1<<16 - 1, 1<<32 - 1
	little, end := binary.LittleEndian, []byte{}
	if always || listed >= most16 || listBytes >= most32 || listAt >= most32 {
		end = little.AppendUint32(end, zip64EndSignature)
		end = little.AppendUint64(end, zip64EndBytes-12)
		end = little.AppendUint16(end, zipVersion45)
		end = little.AppendUint16(end, zipVersion45)
		end = little.AppendUint32(end, 0)
		end = little.AppendUint32(end, 0)
		for _, number := range []uint64{listed, listed, listBytes, listAt} {
			end = little.AppendUint64(end, number)
		}
		end = little.AppendUint32(end, zip64LocatorSign)
		end = little.AppendUint32(end, 0)
		end = little.AppendUint64(end, at)
		end = little.AppendUint32(end, 1)
		listed, listBytes, listAt = most16, most32, most32
	}
	end = little.AppendUint32(end, zipEndSignature)
	end = little.AppendUint32(end, 0)
	end = little.AppendUint16(end, uint16(listed))
	end = little.AppendUint16(end, uint16(listed))
	end = little.AppendUint32(end, uint32(listBytes))
	end = little.AppendUint32(end, uint32(listAt))
	return little.AppendUint16(end, 0)
}
