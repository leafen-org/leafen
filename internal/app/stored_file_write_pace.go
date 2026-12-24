package app

import (
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"

	"leafen.org/leafen/internal/storedfiles"
)

// An uploaded file is stored by copying it into the large-file folder — from
// an agent's spool, from a person's parts, from a page plugin's package, from
// a service's request — and the copies are fed a window at a time: once a
// window more of what goes into that folder is read, counted across every
// copy into it, what waits to be written on its disk is given to the disk
// behind them (paceStoredWrite), so files of gigabytes never stand in memory
// as pages still to be written (file_writeback_linux.go). What comes before a
// copy is written the same way: the spool a file waits in (pacedSpoolWriter)
// — an upload's, a package's and its files', an app endpoint's body, a
// download's —, and each part of a file sent in parts (writeOutStoredPart).

// storedFileWindowBytes is how much of a file is written before the disk is
// given it.
const storedFileWindowBytes = 8 << 20

// pacedStoredFile is file, read by its copy into the large-file folder a
// window at a time.
func pacedStoredFile(app core.App, file *filesystem.File) *filesystem.File {
	if file == nil || file.Reader == nil {
		return file
	}
	paced := *file
	paced.Reader = pacedStoredFileReader{FileReader: file.Reader, folder: filepath.Join(app.DataDir(), storedfiles.Folder)}
	return &paced
}

// writeOutStoredPart writes out what waits to be written on the large-file
// folder's disk, a part of an upload — about a window itself — just stored
// there: its sender is told it is kept once it is on the disk, and the next
// comes with none of it waiting.
func writeOutStoredPart(app core.App) {
	folder, err := os.Open(filepath.Join(app.DataDir(), storedfiles.Folder))
	if err != nil {
		return
	}
	defer folder.Close()
	_ = diskWriteback(folder)
}

// pacedStoredBody is a body a service's store copies into the large-file
// folder as it reads it, paced with every other copy there: a drive's file
// comes as pieces of a few megabytes, each written on its own.
func pacedStoredBody(app core.App, body io.Reader) io.Reader {
	return &pacedStoredRead{Reader: body, folder: filepath.Join(app.DataDir(), storedfiles.Folder)}
}

// storedWritesPace counts the bytes copied into the large-file folder since
// what waited on its disk was last given to it, and holds the writing out
// under way, if any.
var storedWritesPace struct {
	sync.Mutex
	since   int64
	writing chan struct{}
}

// paceStoredWrite counts count bytes more copied into folder. Once a window
// more of them is in, what waits on its disk is written out behind the
// copies, which go on meanwhile: they wait only for the window before to be
// out, so no more than two windows ever wait, and the disk is kept busy.
func paceStoredWrite(folder string, count int) {
	storedWritesPace.Lock()
	storedWritesPace.since += int64(count)
	if storedWritesPace.since < storedFileWindowBytes {
		storedWritesPace.Unlock()
		return
	}
	storedWritesPace.since = 0
	before, writing := storedWritesPace.writing, make(chan struct{})
	storedWritesPace.writing = writing
	storedWritesPace.Unlock()
	if before != nil {
		<-before
	}
	go func() {
		defer close(writing)
		if disk, err := os.Open(folder); err == nil {
			_ = diskWriteback(disk)
			_ = disk.Close()
		}
	}()
}

// pacedRestoredFile is a file of a backup as it is copied to target, paced
// with every other copy, so a large one never stands in memory whole; the
// disk is waited for apart (restoredFiles).
func pacedRestoredFile(source io.Reader, target string) io.Reader {
	// Nowhere else does anything wait on the system (file_writeback_other.go).
	if runtime.GOOS != "linux" {
		return source
	}
	return &pacedStoredRead{Reader: source, folder: filepath.Dir(target)}
}

type pacedStoredFileReader struct {
	filesystem.FileReader
	folder string
}

func (reader pacedStoredFileReader) Open() (io.ReadSeekCloser, error) {
	opened, err := reader.FileReader.Open()
	if err != nil {
		return nil, err
	}
	return &pacedStoredFileRead{ReadSeekCloser: opened, folder: reader.folder}, nil
}

type pacedStoredFileRead struct {
	io.ReadSeekCloser
	folder string
}

func (read *pacedStoredFileRead) Read(data []byte) (int, error) {
	count, err := read.ReadSeekCloser.Read(data)
	paceStoredWrite(read.folder, count)
	return count, err
}

type pacedStoredRead struct {
	io.Reader
	folder string
}

func (read *pacedStoredRead) Read(data []byte) (int, error) {
	count, err := read.Reader.Read(data)
	paceStoredWrite(read.folder, count)
	return count, err
}

// pacedSpoolWriter writes a file that comes from elsewhere — an agent's
// upload, a page plugin's package and the files it holds, an app endpoint's
// body, a file copied from Notion, a download — into its spool, hashing it on
// the way when it has a hasher, and gives the disk each window as it is
// written (spoolWriteback).
type pacedSpoolWriter struct {
	file      *os.File
	hasher    hash.Hash
	size      int64
	windowEnd int64
	err       error
}

// pacedSpoolFrom is a spool written on from at, as a download picks up
// where it stopped.
func pacedSpoolFrom(file *os.File, at int64) *pacedSpoolWriter {
	return &pacedSpoolWriter{file: file, size: at, windowEnd: at - at%storedFileWindowBytes}
}

func (writer *pacedSpoolWriter) Write(data []byte) (int, error) {
	count, err := writer.file.Write(data)
	if writer.hasher != nil {
		writer.hasher.Write(data[:count])
	}
	writer.size += int64(count)
	for writer.size >= writer.windowEnd+storedFileWindowBytes {
		spoolWriteback(writer.file, writer.windowEnd, storedFileWindowBytes)
		writer.windowEnd += storedFileWindowBytes
	}
	if err != nil {
		writer.err = err
	}
	return count, err
}

// restart empties the spool for another part taken in place of the one in it.
func (writer *pacedSpoolWriter) restart() error {
	if writer.hasher != nil {
		writer.hasher.Reset()
	}
	writer.size, writer.windowEnd = 0, 0
	if err := writer.file.Truncate(0); err != nil {
		return err
	}
	_, err := writer.file.Seek(0, io.SeekStart)
	return err
}
