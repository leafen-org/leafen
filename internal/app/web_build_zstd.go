package app

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"runtime/debug"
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
// Mac app's web view) keeps getting gzip, and so does every browser a file
// zstd makes no smaller than gzip does: seven of the smallest came 12–49
// bytes larger.

var webBuildZstdFiles sync.Map // path → *webBuildZstdFile

// webBuildZstdEncoding compresses one file at a time, so an update's first
// visit, asking for a score of files, never sets as many cores to it, and
// with one encoder, kept until it has had nothing to compress for
// webBuildZstdLinger. At its best level an encoder holds tens of MB of
// tables of its own (2026-12-21: made anew for each of the files a first
// visit asked for, they came to 8 GB in ten seconds, which took a 512 MiB
// container's server from 165 to 320 MiB until it had been idle a minute).
var webBuildZstdEncoding webBuildZstdEncoder

// webBuildZstdLinger is how long the encoder is kept after the last file it
// compressed: a first visit's files come a few seconds apart at most.
const webBuildZstdLinger = 10 * time.Second

type webBuildZstdEncoder struct {
	turn    sync.Mutex
	encoder *zstd.Encoder // the turn's holder's
	used    time.Time
}

// webBuildZstdFile is a build file zstd-compressed, or being compressed,
// kept with the size and time of the file it was made from; never changed
// once kept, a made one taking the place of the one being made.
type webBuildZstdFile struct {
	size       int64
	modified   time.Time
	compressed []byte // nil while being made, or when zstd makes it no smaller than gzip does
}

// webBuildZstd is a build file as zstd keeps it for a browser that takes
// it, or nil while it is being made (made behind this answer when it isn't
// yet) or when zstd makes it no smaller than gzip does.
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
	go compressWebBuildZstd(name, info, making)
	return nil
}

func compressWebBuildZstd(name string, info fs.FileInfo, making *webBuildZstdFile) {
	encoding := &webBuildZstdEncoding
	encoding.turn.Lock()
	defer encoding.turn.Unlock()
	made := &webBuildZstdFile{size: making.size, modified: making.modified}
	if content, err := fs.ReadFile(web.Dist(), name); err == nil {
		if encoder := encoding.take(); encoder != nil {
			if compressed := encoder.EncodeAll(content, nil); len(compressed) < webBuildGzipSize(name, info, content) {
				made.compressed = compressed
			}
		}
	}
	webBuildZstdFiles.CompareAndSwap(name, making, made)
}

// take is the encoder, made where there is none; the turn is held.
func (encoding *webBuildZstdEncoder) take() *zstd.Encoder {
	encoding.used = time.Now()
	if encoding.encoder == nil {
		// A window of at most 8 MB, the most a browser takes (RFC 9659).
		encoder, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBestCompression), zstd.WithWindowSize(8<<20),
			zstd.WithEncoderConcurrency(1), zstd.WithLowerEncoderMem(true))
		if err != nil {
			return nil
		}
		encoding.encoder = encoder
		time.AfterFunc(webBuildZstdLinger, encoding.letGoIdle)
	}
	return encoding.encoder
}

// letGoIdle lets the encoder go once it has compressed nothing for
// webBuildZstdLinger, else looks again when it will have; and gives the
// system back what the files compressed took meanwhile, which the server
// would otherwise hold until it had been idle a minute (memory_idle_release.go)
// — a first visit compressing its files is the largest thing a server just
// started or updated does.
func (encoding *webBuildZstdEncoder) letGoIdle() {
	encoding.turn.Lock()
	if idle := time.Since(encoding.used); idle < webBuildZstdLinger {
		time.AfterFunc(webBuildZstdLinger-idle, encoding.letGoIdle)
		encoding.turn.Unlock()
		return
	}
	_ = encoding.encoder.Close()
	encoding.encoder = nil
	encoding.turn.Unlock()
	debug.FreeOSMemory()
}

// webBuildGzipSize is how many bytes a browser without zstd gets of a build
// file: gzipped, as kept or else made and kept here, or whole when gzip
// doesn't make it smaller.
func webBuildGzipSize(name string, info fs.FileInfo, content []byte) int {
	compressed, known := webBuildGzipKept(name, info)
	if !known {
		var buffer bytes.Buffer
		writer, _ := gzip.NewWriterLevel(&buffer, gzip.DefaultCompression)
		if _, err := writer.Write(content); err == nil && writer.Close() == nil {
			compressed = keepWebBuildGzip(name, info, len(content), buffer.Bytes())
		}
	}
	if compressed == nil {
		return len(content)
	}
	return len(compressed)
}
