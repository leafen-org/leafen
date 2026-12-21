package drive

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"leafen.org/leafen/internal/datafiles"
)

// An editor's engine goes gzipped to a browser that takes gzip, as the app's
// own files do: the Hangul editor's WebAssembly is 29 MB as it is and 11 MB
// gzipped, which a NAS's 20 Mbps sends in 4.4 s in place of 11.8 s (measured
// 2026-12-15, rhwp 0.9.2). A file goes from a copy kept in the server's own
// work folder, by the package and the file's path, so one lost costs nothing:
// backups leave the folder out and a start clears what has lain there a day,
// an older package's copies with it (internal/app's data_folder_temp.go).
// Until its copy is there a file goes out gzipped as it is read, at gzip's
// fastest — which a NAS's cores do faster than its network sends —, and the
// copy is made behind, at gzip's default level, one file at a time: the word
// processor's WebAssembly is 50.9 MB at the fastest and 44.1 MB at the default
// (WordCraft 0.21.0), which a browser that takes no zstd (Safari, the desktop
// app's web view, Chrome on a plain-HTTP address) is sent. A file gzip doesn't
// make a tenth smaller is kept as an empty copy and goes as it is from then
// on. What is already compressed (pictures, fonts but TrueType's, archives), a
// part of a file (Range) and a small file go as they are.

const engineGzipLeast = 4 << 10

// engineGzipKinds are the endings of what gzip makes smaller.
var engineGzipKinds = map[string]bool{
	".wasm": true, ".js": true, ".mjs": true, ".css": true, ".json": true, ".html": true, ".svg": true, ".txt": true, ".md": true,
	".map": true, ".ttf": true, ".otf": true, ".xml": true, ".tsv": true, ".csv": true, ".ico": true,
}

// engineGzipFolder is where the gzipped copies are kept, in the folder the
// server keeps its work in beside the drive's file.
func (service *Service) engineGzipFolder() string {
	service.fetched.mu.Lock()
	defer service.fetched.mu.Unlock()
	if service.fetched.folder == "" {
		return ""
	}
	return datafiles.Scratch(filepath.Dir(service.fetched.folder), "office-engine-gzip")
}

// serveEngineGzipped sends one of a package's files gzipped where the
// browser takes it and gzip makes it smaller, and says whether it did.
func (service *Service) serveEngineGzipped(response http.ResponseWriter, request *http.Request, pkg enginePackage, name string) bool {
	info, err := fs.Stat(pkg.Files, name)
	if err != nil || info.IsDir() {
		return false
	}
	return service.serveEngineGzippedFrom(response, request, pkg, name, func() (io.ReadCloser, error) { return pkg.Files.Open(name) }, info.Size())
}

// serveEngineGzippedFrom is serveEngineGzipped of a file of the package's
// read by open, of size bytes: one it keeps unpacked, or one it keeps
// otherwise compressed, unpacked as it goes (engine_zstd.go).
func (service *Service) serveEngineGzippedFrom(response http.ResponseWriter, request *http.Request, pkg enginePackage, name string,
	open func() (io.ReadCloser, error), size int64) bool {
	ending := strings.ToLower(path.Ext(name))
	if !engineGzipKinds[ending] {
		return false
	}
	response.Header().Add("Vary", "Accept-Encoding")
	if request.Header.Get("Range") != "" || !takesGzip(request) || size < engineGzipLeast {
		return false
	}
	folder := service.engineGzipFolder()
	if folder == "" {
		return false
	}
	sum := sha256.Sum256([]byte(pkg.Hash + "\x00" + name))
	kept := filepath.Join(folder, hex.EncodeToString(sum[:16])+".gz")
	kind := engineFileType(name)
	if copied, err := os.Stat(kept); err == nil {
		if copied.Size() == 0 {
			return false
		}
		response.Header().Set("Content-Type", kind)
		response.Header().Set("Content-Encoding", "gzip")
		// Its length said, which the file server leaves out of what it sends encoded: a browser that
		// keeps what it reads in memory alone (a private window) keeps a file up to a size, and reads
		// one it knows larger without keeping it; one it reads on without a length outgrows what it
		// keeps, and a second request of it meanwhile, which shares the copy, breaks off (Chrome).
		response.Header().Set("Content-Length", strconv.FormatInt(copied.Size(), 10))
		// Served as the file at its own address, a package's index.html too,
		// which the file server would send on to its folder by the address.
		served := request.Clone(request.Context())
		served.URL.Path = "/" + filepath.Base(kept)
		http.ServeFileFS(response, served, os.DirFS(folder), filepath.Base(kept))
		return true
	}
	source, err := open()
	if err != nil {
		return false
	}
	defer source.Close()
	response.Header().Set("Content-Type", kind)
	response.Header().Set("Content-Encoding", "gzip")
	response.Header().Del("Content-Length")
	if request.Method == http.MethodHead {
		return true
	}
	// The copy is made behind whether or not this answer goes out whole: the person may have gone meanwhile.
	engineGzipLine.add(engineGzipJob{folder: folder, kept: kept, open: open, size: size})
	writer, _ := gzip.NewWriterLevel(response, gzip.BestSpeed)
	if sent, err := io.Copy(writer, source); err != nil || sent != size {
		// No length says how much was to come, and the browser keeps what comes for a year: what
		// stops short ends as a broken answer, not as a whole file.
		panic(http.ErrAbortHandler)
	}
	if writer.Close() != nil {
		panic(http.ErrAbortHandler)
	}
	return true
}

// engineGzipLine is the files whose copies are still to be made, made one
// at a time behind the answers; one asked for while the line is full waits
// for a later asking.
var engineGzipLine = &engineGzipQueue{waiting: map[string]bool{}}

type engineGzipQueue struct {
	sync.Mutex
	waiting map[string]bool
	jobs    chan engineGzipJob
}

// engineGzipJob is a copy to make at kept, in folder, of what open reads,
// size bytes.
type engineGzipJob struct {
	folder, kept string
	open         func() (io.ReadCloser, error)
	size         int64
}

func (line *engineGzipQueue) add(job engineGzipJob) {
	line.Lock()
	defer line.Unlock()
	if line.waiting[job.kept] {
		return
	}
	if line.jobs == nil {
		line.jobs = make(chan engineGzipJob, 256)
		go line.make()
	}
	select {
	case line.jobs <- job:
		line.waiting[job.kept] = true
	default:
	}
}

func (line *engineGzipQueue) make() {
	for job := range line.jobs {
		makeEngineGzip(job)
		line.Lock()
		delete(line.waiting, job.kept)
		line.Unlock()
	}
}

// makeEngineGzip makes a file's copy, written aside and put in place whole:
// an empty one where gzip gains too little. One that can't be made, on a
// full disk, isn't, and the file goes on being gzipped as it is read.
func makeEngineGzip(job engineGzipJob) {
	if _, err := os.Stat(job.kept); err == nil {
		return
	}
	source, err := job.open()
	if err != nil {
		return
	}
	defer source.Close()
	copied := newCopyBeside(job.folder)
	defer copied.drop()
	if copied.failed {
		return
	}
	writer, _ := gzip.NewWriterLevel(copied, gzip.DefaultCompression)
	if sent, err := io.Copy(writer, source); err != nil || sent != job.size || writer.Close() != nil {
		return
	}
	if copied.length >= job.size*9/10 {
		// Kept empty: gzip gained too little, and the file goes as it is from now on.
		_ = os.WriteFile(job.kept, nil, 0o600)
		return
	}
	copied.keep(job.kept)
}

// engineFileType is the type a package's file is answered as, by its name.
func engineFileType(name string) string {
	ending := strings.ToLower(path.Ext(name))
	if ending == ".wasm" {
		return "application/wasm"
	}
	if kind := mime.TypeByExtension(ending); kind != "" {
		return kind
	}
	return "application/octet-stream"
}

// takesGzip says the browser takes gzip: it names it, and not with q=0.
func takesGzip(request *http.Request) bool {
	for _, part := range strings.Split(request.Header.Get("Accept-Encoding"), ",") {
		name, weight, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			weight = strings.ReplaceAll(strings.TrimSpace(weight), " ", "")
			return weight != "q=0" && weight != "q=0.0" && weight != "q=0.00" && weight != "q=0.000"
		}
	}
	return false
}

// copyBeside is a copy made of what is written to it, which never fails a
// write: one that can't be made or written, on a full disk, isn't kept.
type copyBeside struct {
	file   *os.File
	failed bool
	length int64
}

func newCopyBeside(folder string) *copyBeside {
	_ = os.MkdirAll(folder, 0o700)
	file, err := os.CreateTemp(folder, ".making-*")
	return &copyBeside{file: file, failed: err != nil}
}

func (copied *copyBeside) Write(bytes []byte) (int, error) {
	copied.length += int64(len(bytes))
	if !copied.failed {
		_, err := copied.file.Write(bytes)
		copied.failed = err != nil
	}
	return len(bytes), nil
}

// keep puts the copy, whole, at a path.
func (copied *copyBeside) keep(path string) {
	if !copied.failed && copied.file.Close() == nil {
		_ = os.Rename(copied.file.Name(), path)
	}
}

// drop lets go of what wasn't kept.
func (copied *copyBeside) drop() {
	if copied.file != nil {
		_ = copied.file.Close()
		_ = os.Remove(copied.file.Name())
	}
}
