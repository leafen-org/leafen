package webscreens

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A service's build files go gzipped to a browser that takes gzip, as the
// app's own do (internal/app's web_build_files.go): the office's page code is
// 929 KB as it is and 279 KB gzipped, which a NAS's 20 Mbps sends in 0.11 s in
// place of 0.37 s, on the way to the first look at a file opened in a browser
// that has none of it yet. Each is compressed the first time it is asked for
// (or the first time since a development build changed it), at gzip's default
// level, and kept; one gzip makes no tenth smaller goes as it is.

// gzippedKinds are the endings of the build files gzip makes smaller.
var gzippedKinds = map[string]bool{".js": true, ".mjs": true, ".css": true, ".json": true, ".svg": true,
	".html": true, ".txt": true, ".map": true, ".webmanifest": true, ".wasm": true}

// gzippedLeast is the size under which a file goes as it is: there is nothing to gain.
const gzippedLeast = 1 << 10

// gzipped keeps the copies made, by the screens' path and the file's name.
var gzipped sync.Map

type gzippedKey struct{ prefix, name string }

// gzippedFile is a build file gzipped, with the size and time of the file it
// was made from; compressed is nil where gzip gained too little.
type gzippedFile struct {
	size       int64
	modified   time.Time
	compressed []byte
}

// serveGzipped answers a build file gzipped where it gains, and says
// whether it did; the headers but the encoding's are already set.
func (s Screens) serveGzipped(response http.ResponseWriter, request *http.Request, name string, info fs.FileInfo) bool {
	extension := strings.ToLower(path.Ext(name))
	if !gzippedKinds[extension] || info.Size() < gzippedLeast {
		return false
	}
	response.Header().Add("Vary", "Accept-Encoding")
	if request.Header.Get("Range") != "" || !takesGzip(request) {
		return false
	}
	compressed := gzippedCopy(s.Dist, gzippedKey{s.Prefix, name}, info)
	if compressed == nil {
		return false
	}
	header := response.Header()
	if kind := mime.TypeByExtension(extension); kind != "" {
		header.Set("Content-Type", kind)
	}
	header.Set("Content-Encoding", "gzip")
	header.Set("Content-Length", strconv.Itoa(len(compressed)))
	response.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = response.Write(compressed)
	}
	return true
}

// gzippedCopy is a build file gzipped, made the first time it's asked (or
// the first time since the file changed), or nil where gzip gains too little.
func gzippedCopy(dist fs.FS, key gzippedKey, info fs.FileInfo) []byte {
	if kept, ok := gzipped.Load(key); ok {
		if file := kept.(gzippedFile); file.size == info.Size() && file.modified.Equal(info.ModTime()) {
			return file.compressed
		}
	}
	content, err := fs.ReadFile(dist, key.name)
	if err != nil {
		return nil
	}
	var buffer bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&buffer, gzip.DefaultCompression)
	_, _ = writer.Write(content)
	_ = writer.Close()
	var compressed []byte
	if buffer.Len() < len(content)*9/10 {
		compressed = buffer.Bytes()
	}
	gzipped.Store(key, gzippedFile{size: info.Size(), modified: info.ModTime(), compressed: compressed})
	return compressed
}

// takesGzip says the browser takes gzip: it names it, and not with q=0.
func takesGzip(request *http.Request) bool {
	for _, part := range strings.Split(request.Header.Get("Accept-Encoding"), ",") {
		coding, quality, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") && strings.ReplaceAll(strings.TrimSpace(quality), " ", "") != "q=0" {
			return true
		}
	}
	return false
}
