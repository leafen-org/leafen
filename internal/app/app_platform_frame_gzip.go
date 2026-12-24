//go:build !leafen_noapps

package app

import (
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appframe"
	"leafen.org/leafen/internal/keptzstd"
)

// An app's files in the file storage go gzipped from a copy kept in the data
// folder (frameGzipDirName), made once at gzip's default level after a file
// is first asked for; until then it is gzipped as it goes out, at gzip's
// fastest, which a NAS's cores do faster than its network sends. A file gzip
// makes no tenth smaller is kept as an empty copy and goes as it is. Copies
// go by the file's SHA-256, as the files do, so a file two versions share is
// compressed once. A file kept zstd-compressed (app_platform_frame_zstd.go)
// is copied unpacked, gzipped, by the SHA-256 of what is kept.

var appFrameGzipWriters = sync.Pool{New: func() any {
	writer, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return writer
}}

// The files waiting to be kept gzipped, one at a time; a file asked for
// while the line is full waits for a later asking.
var appFrameGzipLine = struct {
	sync.Mutex
	waiting map[string]bool
	jobs    chan appFrameGzipJob
}{waiting: map[string]bool{}}

type appFrameGzipJob struct {
	app  core.App
	file storedAppPackageFile
	// unpacked is the size of a file kept zstd-compressed unpacked, which its copy is gzipped from; 0 for another.
	unpacked int64
}

func appFrameGzipPath(app core.App, sha string) string {
	return filepath.Join(app.DataDir(), frameGzipDirName, sha+".gz")
}

// sendAppFrameStream sends an app file the file storage holds, with its
// status line.
func sendAppFrameStream(event *core.RequestEvent, file storedAppPackageFile, filePath string, stream io.ReadSeekCloser) error {
	w, request := event.Response, event.Request
	if file.Size < responseCompressionMinBytes || !appframe.GzipWanted(w, request, file.ContentType, filePath) {
		http.ServeContent(w, request, "", time.Time{}, stream)
		return nil
	}
	if sent, asPlain, err := sendAppFrameGzipCopy(event, file.SHA256); sent || err != nil {
		return err
	} else if asPlain {
		http.ServeContent(w, request, "", time.Time{}, stream)
		return nil
	}
	queueAppFrameGzip(event.App, file, 0)
	return sendFrameGzipping(w, request, stream)
}

// sendAppFrameGzipCopy sends the gzipped copy kept of a file, by its
// SHA-256, and says whether it did; or that the copy kept is empty, gzip
// having gained too little, and the file goes as it is.
func sendAppFrameGzipCopy(event *core.RequestEvent, sha string) (sent, asPlain bool, err error) {
	w, request := event.Response, event.Request
	kept, err := os.Open(appFrameGzipPath(event.App, sha))
	if err != nil {
		return false, false, nil
	}
	defer kept.Close()
	info, err := kept.Stat()
	if err != nil {
		return false, false, nil
	}
	if info.Size() == 0 {
		return false, true, nil
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return true, false, nil
	}
	_, err = io.Copy(w, kept)
	return true, false, err
}

// sendFrameGzipping sends a frame file gzipped as it goes, with its status
// line.
func sendFrameGzipping(w http.ResponseWriter, request *http.Request, body io.Reader) error {
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Del("Content-Length")
	w.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return nil
	}
	writer := appFrameGzipWriters.Get().(*gzip.Writer)
	writer.Reset(w)
	defer func() {
		writer.Reset(io.Discard)
		appFrameGzipWriters.Put(writer)
	}()
	if _, err := io.Copy(writer, body); err != nil {
		return err
	}
	return writer.Close()
}

func queueAppFrameGzip(app core.App, file storedAppPackageFile, unpacked int64) {
	line := &appFrameGzipLine
	line.Lock()
	defer line.Unlock()
	if line.waiting[file.SHA256] {
		return
	}
	if line.jobs == nil {
		line.jobs = make(chan appFrameGzipJob, 1024)
		go keepAppFrameGzips(line.jobs)
	}
	select {
	case line.jobs <- appFrameGzipJob{app: app, file: file, unpacked: unpacked}:
		line.waiting[file.SHA256] = true
	default:
	}
}

func keepAppFrameGzips(jobs chan appFrameGzipJob) {
	for job := range jobs {
		// A defect in one file's copy fails it alone (panic_guard.go).
		if err := guardedError(job.app, "app file gzip", func() error { return keepAppFrameGzip(job.app, job.file, job.unpacked) }); err != nil {
			job.app.Logger().Warn("leafen app file gzip failed", "sha256", job.file.SHA256, "error", err)
		}
		appFrameGzipLine.Lock()
		delete(appFrameGzipLine.waiting, job.file.SHA256)
		appFrameGzipLine.Unlock()
	}
}

// keepAppFrameGzip makes a file's gzipped copy, written aside and put in
// place whole: of a file kept zstd-compressed, of its unpacked bytes.
func keepAppFrameGzip(app core.App, file storedAppPackageFile, unpacked int64) error {
	folder := filepath.Join(app.DataDir(), frameGzipDirName)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if _, swept := appFrameGzipFoldersSwept.LoadOrStore(folder, true); !swept {
		removeAbandonedAppFrameGzips(folder)
	}
	fsys, reader, err := openAppPackageFile(app, file)
	if err != nil {
		return err
	}
	defer fsys.Close()
	defer reader.Close()
	var source io.Reader = reader
	size := file.Size
	if unpacked > 0 {
		unpacking, err := keptzstd.Unpack(reader)
		if err != nil {
			return err
		}
		defer unpacking.Close()
		source, size = unpacking, unpacked
	}
	spool, err := os.CreateTemp(folder, appFrameGzipSpoolPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(spool.Name())
	writer, _ := gzip.NewWriterLevel(spool, gzip.DefaultCompression)
	copied, err := io.Copy(writer, source)
	if err == nil && copied != size {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		err = writer.Close()
	}
	if closed := spool.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	if info, err := os.Stat(spool.Name()); err != nil {
		return err
	} else if info.Size() >= size*9/10 {
		if err := os.Truncate(spool.Name(), 0); err != nil {
			return err
		}
	}
	return os.Rename(spool.Name(), appFrameGzipPath(app, file.SHA256))
}

const appFrameGzipSpoolPrefix = ".making-"

var appFrameGzipFoldersSwept sync.Map

// removeAbandonedAppFrameGzips removes copies left half made by a process
// that stopped while making them.
func removeAbandonedAppFrameGzips(folder string) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), appFrameGzipSpoolPrefix) {
			continue
		}
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
}
