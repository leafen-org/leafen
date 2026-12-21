package webscreens

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/keptzstd"
)

// A build may keep a large file zstd-compressed (shared-web/build/
// keptZstd.mjs: the messenger's camera backgrounds' WebAssembly, 13.8 MB as
// it is and 2.8 MB kept), under its name with ".zst" after it: answered at
// the file's own address, its bytes as they are to a browser that takes
// zstd, else unpacked — gzipped where the browser takes gzip, the copy made
// once and kept as a build file's are (gzipped.go), so a browser without
// zstd (Safari, the Mac app's and Linux app's web views) is sent no more
// than before.

// serveKept answers a build file kept zstd-compressed, and says whether the
// build has the name so; the headers but the encoding's are already set.
func (s Screens) serveKept(response http.ResponseWriter, request *http.Request, name string) bool {
	keptName := name + keptzstd.Ending
	info, err := fs.Stat(s.Dist, keptName)
	if err != nil || info.IsDir() {
		return false
	}
	file, err := s.Dist.Open(keptName)
	if err != nil {
		return false
	}
	unpacked, err := keptzstd.UnpackedSize(file)
	_ = file.Close()
	if err != nil {
		return false
	}
	if strings.HasPrefix(name, "assets/") {
		response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		AnswerEveryOrigin(response.Header())
	}
	kind := mime.TypeByExtension(path.Ext(name))
	if kind == "" {
		kind = "application/octet-stream"
	}
	kept := keptzstd.Kept{Open: func() (io.ReadCloser, error) { return s.Dist.Open(keptName) }, Size: info.Size(), Unpacked: unpacked}
	keptzstd.Serve(response, request, kept, kind, func(kept keptzstd.Kept) bool {
		if request.Header.Get("Range") != "" || !takesGzip(request) {
			return false
		}
		compressed := keptGzipped(gzippedKey{s.Prefix, keptName}, info, kept)
		if compressed == nil {
			return false
		}
		header := response.Header()
		header.Set("Content-Encoding", "gzip")
		header.Set("Content-Length", strconv.Itoa(len(compressed)))
		response.WriteHeader(http.StatusOK)
		if request.Method != http.MethodHead {
			_, _ = response.Write(compressed)
		}
		return true
	})
	return true
}

// keptGzipped is a kept file unpacked and gzipped, made the first time it's
// asked (or the first time since the file changed) and kept with the build
// files' gzipped copies.
func keptGzipped(key gzippedKey, info fs.FileInfo, kept keptzstd.Kept) []byte {
	if copied, ok := gzipped.Load(key); ok {
		if file := copied.(gzippedFile); file.size == info.Size() && file.modified.Equal(info.ModTime()) {
			return file.compressed
		}
	}
	unpacking, err := kept.Unpacking()
	if err != nil {
		return nil
	}
	defer unpacking.Close()
	var buffer bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&buffer, gzip.DefaultCompression)
	if _, err := io.Copy(writer, unpacking); err != nil {
		return nil
	}
	_ = writer.Close()
	gzipped.Store(key, gzippedFile{size: info.Size(), modified: info.ModTime(), compressed: buffer.Bytes()})
	return buffer.Bytes()
}
