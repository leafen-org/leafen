package app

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
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/webscreens"
	"leafen.org/leafen/web"
)

// The app's build files go as small and as seldom as they can (2026-10-17:
// a first load is several megabytes of script, which took over two minutes
// through a speed-limited relay). Scripts, styles
// and other text go zstd-compressed to a browser that takes it once kept so
// (web_build_zstd.go), else gzipped to one that takes that, compressed once
// and kept; files whose names carry their content's hash (assets/, fonts/) are
// kept by the browser for a year without asking again. A file is gzipped as
// it is first asked for, and sent as it is gzipped, so after an update the
// first page waits on it as little as it can: at gzip's default level, about
// half the time of its best for files 0.2% larger (2026-11-18, on a
// NAS-class server the first page after an update showed in 2.9–3.3 s
// instead of 3.4–4.9 s).

var (
	webBuildGzipped  sync.Map // path → webBuildGzippedFile
	webBuildTextKind = map[string]bool{".js": true, ".mjs": true, ".css": true, ".json": true, ".svg": true,
		".html": true, ".txt": true, ".map": true, ".webmanifest": true, ".wasm": true}
)

// webBuildGzippedFile is a build file gzipped, kept with the size and time
// of the file it was made from. An embedded build never changes, so each of
// its files is compressed once; a development build that reads the web build
// from disk (web/dist_devweb.go) compresses a file anew once a fresh build
// has changed it.
type webBuildGzippedFile struct {
	size       int64
	modified   time.Time
	compressed []byte // nil when gzip wouldn't make it smaller
}

// The app's manifest goes as a manifest: Go knows no type for its name's
// ending, so it went as plain text.
func init() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// serveWebBuildFile serves a build file, or leaves it to serve when it isn't
// one this build has or there's nothing to add. A browser opening an
// address shaped like a file this build hasn't — /robots.txt, a mistyped or
// old link — is answered by the app saying it has no such page, with 404,
// not by the framework's error in JSON (2026-12-02: a visitor's phone showed
// {"data":{},"message":"File not found.","status":404}); a module, a style or a
// picture a page asks for stays simply missing.
func serveWebBuildFile(request *core.RequestEvent, serve func(*core.RequestEvent) error) error {
	name := strings.TrimPrefix(path.Clean("/"+request.Request.URL.Path), "/")
	info, err := fs.Stat(web.Dist(), name)
	if err != nil || info.IsDir() {
		if webDocumentRequest(request.Request) {
			return serveAppDocumentAs(request, http.StatusNotFound)
		}
		return serve(request)
	}
	header := request.Response.Header()
	webscreens.AnswerEveryOrigin(header)
	header.Set("Access-Control-Expose-Headers", exposedClientHeaders)
	if strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "fonts/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	extension := strings.ToLower(path.Ext(name))
	if !webBuildTextKind[extension] || request.Request.Header.Get("Range") != "" {
		return serve(request)
	}
	// zstd where the browser takes it and the file is kept so (web_build_zstd.go), else gzip.
	coding, compressed, known := "zstd", webBuildZstd(request.Request, name, info), true
	if compressed == nil && acceptsGzip(request.Request) {
		coding = "gzip"
		compressed, known = webBuildGzipKept(name, info)
	}
	if !known {
		return serveWebBuildGzipping(request, name, info, extension)
	}
	if compressed == nil {
		return serve(request)
	}
	webBuildCompressedHeaders(header, extension, coding)
	header.Set("Content-Length", strconv.Itoa(len(compressed)))
	request.Response.WriteHeader(http.StatusOK)
	if request.Request.Method != http.MethodHead {
		_, _ = request.Response.Write(compressed)
	}
	return nil
}

func webBuildCompressedHeaders(header http.Header, extension, coding string) {
	header.Add("Vary", "Accept-Encoding")
	if kind := mime.TypeByExtension(extension); kind != "" {
		header.Set("Content-Type", kind)
	}
	header.Set("Content-Encoding", coding)
}

// serveWebBuildGzipping answers a file not yet kept gzipped as it gzips it,
// and keeps what it made. Gzipped whole before its first byte went, the
// reading view's 4.9 MB of script, asked for first after an update, began
// to come 0.42–0.48 s after it was asked for from a NAS-class server and
// came whole after 1.04–1.10 s; gzipped as it goes, 0.21–0.22 and
// 0.83–0.85 s (2026-12-16).
func serveWebBuildGzipping(request *core.RequestEvent, name string, info fs.FileInfo, extension string) error {
	content, err := fs.ReadFile(web.Dist(), name)
	if err != nil {
		return err
	}
	webBuildCompressedHeaders(request.Response.Header(), extension, "gzip")
	request.Response.WriteHeader(http.StatusOK)
	var buffer bytes.Buffer
	sending := request.Request.Method != http.MethodHead
	out := io.Writer(&buffer)
	if sending {
		out = io.MultiWriter(request.Response, &buffer)
	}
	// Each block goes out as gzip makes it; a browser that went stops it
	// within a piece, and what was made is not kept.
	writer, _ := gzip.NewWriterLevel(out, gzip.DefaultCompression)
	for rest := content; len(rest) > 0; {
		piece := rest[:min(len(rest), 256<<10)]
		rest = rest[len(piece):]
		if _, err := writer.Write(piece); err != nil {
			return nil
		}
	}
	if writer.Close() != nil {
		return nil
	}
	keepWebBuildGzip(name, info, len(content), buffer.Bytes())
	return nil
}

// webBuildGzipKept is a build file as kept gzipped, made the first time it's
// asked (or the first time since the file changed), or nil when gzip
// wouldn't make it smaller; known is false until it is made.
func webBuildGzipKept(name string, info fs.FileInfo) (compressed []byte, known bool) {
	if kept, ok := webBuildGzipped.Load(name); ok {
		if file, _ := kept.(webBuildGzippedFile); file.size == info.Size() && file.modified.Equal(info.ModTime()) {
			return file.compressed, true
		}
	}
	return nil, false
}

// keepWebBuildGzip keeps a build file gzipped, or that gzip doesn't make it
// smaller, and answers what it kept.
func keepWebBuildGzip(name string, info fs.FileInfo, size int, gzipped []byte) []byte {
	var compressed []byte
	if len(gzipped) < size*9/10 {
		compressed = gzipped
	}
	webBuildGzipped.Store(name, webBuildGzippedFile{size: info.Size(), modified: info.ModTime(), compressed: compressed})
	return compressed
}

func acceptsGzip(request *http.Request) bool {
	for _, part := range strings.Split(request.Header.Get("Accept-Encoding"), ",") {
		coding, quality, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(coding), "gzip") && strings.ReplaceAll(strings.TrimSpace(quality), " ", "") != "q=0" {
			return true
		}
	}
	return false
}

// webDocumentRequest says whether a request is a browser opening a page:
// its navigation asks for HTML first, a script's, a style's or a picture's
// never does. The app's service worker passes a navigation on as a fetch of
// its own, which keeps the navigation's Accept but not always its kind.
func webDocumentRequest(request *http.Request) bool {
	switch request.Header.Get("Sec-Fetch-Dest") {
	case "document", "iframe", "frame":
		return true
	case "", "empty":
		return strings.Contains(request.Header.Get("Accept"), "text/html")
	}
	return false
}
