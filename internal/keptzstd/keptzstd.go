// Package keptzstd answers the files a package keeps zstd-compressed — a
// file named with ".zst" after its name, standing for the file of that name —
// as the files they stand for. An editor's engine is tens of megabytes of
// WebAssembly, which zstd makes a fifth of its size where gzip makes a third
// (WordCraft 0.21.0: 127.6 MB, 44.4 MB gzipped at level 9, 28.2 MB with zstd
// at level 19), so the executable, the desktop app and the image carry that
// much less, and a browser that takes zstd is sent that much less: the bytes
// kept, as they are, with Content-Encoding zstd, which it unpacks as they
// come. Another browser is sent the file unpacked, which the server unpacks
// as it goes: gzipped where it takes gzip (the caller's way, which may keep
// a gzipped copy), else as it is. The file is compressed with a window of at
// most 8 MB, the most a browser takes (RFC 9659), and names its size.
package keptzstd

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// Ending is what a kept file's name ends in.
const Ending = ".zst"

// UnpackedLength names, in an answer, the size the file has unpacked: a page
// that counts what has come of it, which comes unpacked by the browser, counts
// it against that, and one that keeps the file tells by it whether it came whole.
const UnpackedLength = "X-Leafen-Unpacked-Length"

// SayUnpacked says in an answer's headers the size its file has unpacked,
// however the answer sends it.
func SayUnpacked(header http.Header, size int64) {
	header.Set(UnpackedLength, strconv.FormatInt(size, 10))
	// A page with no origin of its own (an app's frame) reads them too.
	header.Set("Access-Control-Expose-Headers", "Content-Encoding, "+UnpackedLength)
}

// Kept is a kept file: how to read its bytes, how many there are, and how
// many it has unpacked.
type Kept struct {
	Open     func() (io.ReadCloser, error)
	Size     int64
	Unpacked int64
}

// Takes says the browser takes zstd: it names it, and not with q=0.
func Takes(request *http.Request) bool {
	for _, part := range strings.Split(request.Header.Get("Accept-Encoding"), ",") {
		name, weight, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), "zstd") {
			continue
		}
		value, weighed := strings.CutPrefix(strings.ReplaceAll(strings.TrimSpace(weight), " ", ""), "q=")
		q, err := strconv.ParseFloat(value, 64)
		return !weighed || err != nil || q > 0
	}
	return false
}

// UnpackedSize is the size a kept file has unpacked, as its frame's header
// names it.
func UnpackedSize(file io.Reader) (int64, error) {
	head := make([]byte, zstd.HeaderMaxSize)
	read, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return 0, err
	}
	var header zstd.Header
	if err := header.Decode(head[:read]); err != nil {
		return 0, err
	}
	if !header.HasFCS {
		return 0, errors.New("the file doesn't name its size")
	}
	return int64(header.FrameContentSize), nil
}

// Unpacking opens a kept file unpacked.
func (kept Kept) Unpacking() (io.ReadCloser, error) {
	file, err := kept.Open()
	if err != nil {
		return nil, err
	}
	reader, err := Unpack(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return unpacking{reader, file}, nil
}

// Unpack reads what a kept file's bytes read hold, unpacked; closing it
// leaves those bytes' reader open.
func Unpack(file io.Reader) (io.ReadCloser, error) {
	decoder, err := zstd.NewReader(file, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
	if err != nil {
		return nil, err
	}
	return decoder.IOReadCloser(), nil
}

type unpacking struct {
	io.ReadCloser
	file io.Closer
}

func (reader unpacking) Close() error {
	_ = reader.ReadCloser.Close()
	return reader.file.Close()
}

// Serve answers a kept file as the file it stands for, of contentType, with
// the headers already set on response: its bytes as they are to a browser
// that takes zstd and asks for all of it; else unpacked, through gzipped
// where that answers (it says whether it did), else as it is. A part of it
// (Range) is answered with all of it.
func Serve(response http.ResponseWriter, request *http.Request, kept Kept, contentType string, gzipped func(Kept) bool) {
	header := response.Header()
	header.Add("Vary", "Accept-Encoding")
	header.Set("Content-Type", contentType)
	SayUnpacked(header, kept.Unpacked)
	if Takes(request) {
		send(response, request, kept.Open, kept.Size, "zstd")
		return
	}
	if gzipped != nil && gzipped(kept) {
		return
	}
	send(response, request, kept.Unpacking, kept.Unpacked, "")
}

// send answers what open reads, of length bytes, in an encoding or none.
func send(response http.ResponseWriter, request *http.Request, open func() (io.ReadCloser, error), length int64, encoding string) {
	header := response.Header()
	header.Del("Accept-Ranges")
	if encoding != "" {
		header.Set("Content-Encoding", encoding)
	}
	file, err := open()
	if err != nil {
		http.Error(response, "the file can't be read now", http.StatusServiceUnavailable)
		return
	}
	defer file.Close()
	header.Set("Content-Length", strconv.FormatInt(length, 10))
	response.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return
	}
	if sent, err := io.Copy(response, file); err != nil || sent != length {
		// The length said how much was to come: what stops short ends as a broken answer, not as a whole file.
		panic(http.ErrAbortHandler)
	}
}
