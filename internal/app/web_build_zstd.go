package app

import (
	"io/fs"
	"net/http"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"leafen.org/leafen/internal/keptzstd"
	"leafen.org/leafen/web"
)

// A browser that takes zstd (Chromium's, Firefox, the Windows app's web
// view) gets the app's scripts and styles zstd-compressed at its best level:
// 11–16% fewer bytes than gzip's default level for the reading view, the
// boot and a database view (2026-12-16: 4.9, 3.2 and 2.0 MB of script, 1.55,
// 0.99 and 0.62 MB gzipped) — a first visit's code over a 20 Mbps link
// comes about a fifth of a second sooner. That level takes a few times
// gzip's time, which a first visit after an update would have waited on (on
// a NAS-class server about 2.7 s for the reading view alone), so a file is
// compressed behind the answers, one file at a time, and until it is kept
// the file goes gzipped as before. A browser without zstd (Safari, the
// Mac app's web view) keeps getting gzip.

var (
	webBuildZstdFiles sync.Map // path → *webBuildZstdFile
	// One file is compressed at a time, so an update's first visit, asking
	// for a score of files, never sets as many cores to it.
	webBuildZstdTurn sync.Mutex
)

// webBuildZstdFile is a build file zstd-compressed, or being compressed,
// kept with the size and time of the file it was made from; never changed
// once kept, a made one taking the place of the one being made.
type webBuildZstdFile struct {
	size       int64
	modified   time.Time
	compressed []byte // nil while being made, or when zstd wouldn't make it smaller
}

// webBuildZstd is a build file as zstd keeps it for a browser that takes
// it, or nil while it is being made (made behind this answer when it isn't
// yet) or when zstd wouldn't make it smaller.
func webBuildZstd(request *http.Request, name string, info fs.FileInfo) []byte {
	if !keptzstd.Takes(request) {
		return nil
	}
	making := &webBuildZstdFile{size: info.Size(), modified: info.ModTime()}
	kept, found := webBuildZstdFiles.LoadOrStore(name, making)
	if found {
		file, _ := kept.(*webBuildZstdFile)
		if file != nil && file.size == info.Size() && file.modified.Equal(info.ModTime()) {
			return file.compressed
		}
		// A development build changed the file: made again for the new one.
		if !webBuildZstdFiles.CompareAndSwap(name, kept, making) {
			return nil
		}
	}
	go compressWebBuildZstd(name, making)
	return nil
}

func compressWebBuildZstd(name string, making *webBuildZstdFile) {
	webBuildZstdTurn.Lock()
	defer webBuildZstdTurn.Unlock()
	made := &webBuildZstdFile{size: making.size, modified: making.modified}
	if content, err := fs.ReadFile(web.Dist(), name); err == nil {
		// A window of at most 8 MB, the most a browser takes (RFC 9659).
		encoder, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBestCompression), zstd.WithWindowSize(8<<20),
			zstd.WithEncoderConcurrency(1), zstd.WithLowerEncoderMem(true))
		if err == nil {
			if compressed := encoder.EncodeAll(content, nil); len(compressed) < len(content)*9/10 {
				made.compressed = compressed
			}
			_ = encoder.Close()
		}
	}
	webBuildZstdFiles.CompareAndSwap(name, making, made)
}
