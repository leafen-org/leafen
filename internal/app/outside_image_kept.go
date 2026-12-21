package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// A picture shown at an address the server signed is read from its site once
// and kept a while: whoever keeps the picture learns neither who looks at it
// nor when each of them does, and a channel full of readers asks for it once.
// What is kept lies in the data folder's temporary one, which a start clears,
// and the least lately shown goes first once it holds too much.

const (
	// outsidePictureKept is how long a picture read is shown as it was, and
	// outsidePictureMissed how long its site isn't asked again for one it
	// said isn't there.
	outsidePictureKept   = 24 * time.Hour
	outsidePictureMissed = 5 * time.Minute
	// outsidePictureUnreached is how long a site that couldn't be reached
	// isn't tried again for the same picture, so a page of them says so at
	// once the next time.
	outsidePictureUnreached = time.Minute
	// outsidePictureMostBytes bounds one shown: larger than one copied
	// (outsideImageMaxBytes), as a page has always drawn a photo of any
	// size, and those past that size are read one at a time.
	// outsidePictureTimeout is how long its site has to give one.
	outsidePictureMostBytes = 100 << 20
	outsidePictureTimeout   = time.Minute
	// outsidePicturesMostBytes and outsidePicturesMost bound what is kept.
	outsidePicturesMostBytes = 256 << 20
	outsidePicturesMost      = 10_000
)

var (
	// errOutsidePictureBusy is a picture not read as too many are at once.
	errOutsidePictureBusy = errors.New("too many pictures are being read at once")
	// errOutsidePictureMissing is a site's own answer that it has no such
	// picture, beside what was wrong with it.
	errOutsidePictureMissing = errors.New("the site has no such picture")
)

func outsidePictureMissing(err error) error { return errors.Join(err, errOutsidePictureMissing) }

// outsidePicture is one read: its file and the kind it sniffs as, or why
// there is none.
type outsidePicture struct {
	file, kind  string
	bytes       int64
	err         error
	until, seen time.Time
}

// outsidePictures are those kept, by their addresses.
type outsidePictures struct {
	dataDir string
	client  *http.Client
	reading singleflight.Group
	// large is held by the one read past outsideImageMaxBytes.
	large chan struct{}

	mu    sync.Mutex
	dir   string
	kept  map[string]outsidePicture
	bytes int64
}

func newOutsidePictures(dataDir string, client *http.Client) *outsidePictures {
	return &outsidePictures{dataDir: dataDir, client: client, large: make(chan struct{}, 1), kept: map[string]outsidePicture{}}
}

// open is the picture at a public address, kept or read now — once for all
// who ask meanwhile, and to its end though whoever asked first leaves —,
// with one of holder's reads held while it is (outbound_fetch_gate.go).
func (pictures *outsidePictures) open(ctx context.Context, address, holder string) (*os.File, string, error) {
	if file, kind, err, known := pictures.opened(address); known {
		return file, kind, err
	}
	read := pictures.reading.DoChan(address, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), outboundFetchQueueWait+outsidePictureTimeout)
		defer cancel()
		return nil, guardedError(nil, "outside picture", func() error { return pictures.read(ctx, address, holder) })
	})
	select {
	case done := <-read:
		if done.Err != nil {
			return nil, "", done.Err
		}
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	file, kind, err, known := pictures.opened(address)
	if !known {
		// Gone again at once: others took all the room there is.
		return nil, "", errOutsidePictureBusy
	}
	return file, kind, err
}

// had is whether what became of a picture is known, and what: nil for one
// kept.
func (pictures *outsidePictures) had(address string) (bool, error) {
	file, _, err, known := pictures.opened(address)
	if file != nil {
		_ = file.Close()
	}
	return known, err
}

// opened is a picture kept, known false where there is none.
func (pictures *outsidePictures) opened(address string) (file *os.File, kind string, err error, known bool) {
	pictures.mu.Lock()
	defer pictures.mu.Unlock()
	one, ok := pictures.kept[address]
	if !ok {
		return nil, "", nil, false
	}
	now := time.Now()
	if !now.Before(one.until) {
		pictures.dropLocked(address)
		return nil, "", nil, false
	}
	if one.err != nil {
		return nil, "", one.err, true
	}
	if file, err = os.Open(one.file); err != nil {
		pictures.dropLocked(address)
		return nil, "", nil, false
	}
	one.seen = now
	pictures.kept[address] = one
	return file, one.kind, nil, true
}

// read reads a picture from its site and keeps it, or keeps that it isn't
// there or, a shorter while, that its site couldn't be reached.
func (pictures *outsidePictures) read(ctx context.Context, address, holder string) error {
	release, held := pictureFetches.hold(ctx, holder, outboundFetchQueueWait)
	if !held {
		return errOutsidePictureBusy
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, outsidePictureTimeout)
	defer cancel()
	one, err := pictures.fetch(ctx, address)
	switch {
	case errors.Is(err, errOutwardConnectionsOff):
		// The switch answers at once, and may be turned on any moment.
		return err
	case errors.Is(err, errOutsidePictureMissing):
		one = outsidePicture{err: err, until: time.Now().Add(outsidePictureMissed)}
	case err != nil:
		one = outsidePicture{err: err, until: time.Now().Add(outsidePictureUnreached)}
	}
	pictures.keep(address, one)
	return nil
}

// fetch writes a picture to a file as it comes, at most
// outsidePictureMostBytes of it.
func (pictures *outsidePictures) fetch(ctx context.Context, address string) (outsidePicture, error) {
	response, err := requestOutsidePicture(ctx, pictures.client, address, outsidePictureMostBytes)
	if err != nil {
		return outsidePicture{}, err
	}
	defer response.Body.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(response.Body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return outsidePicture{}, classifyURLMetadataFetchError(ctx, err)
	}
	head = head[:n]
	body, kind := io.MultiReader(bytes.NewReader(head), response.Body), outsideDrawingKind
	if holdsOutsideDrawing(response.Header.Get("Content-Type"), head) {
		drawing, err := outsideDrawing(body)
		if err != nil {
			return outsidePicture{}, err
		}
		body = bytes.NewReader(drawing)
	} else if kind, err = outsidePictureKind(head); err != nil {
		return outsidePicture{}, err
	}
	dir, err := pictures.folder()
	if err != nil {
		return outsidePicture{}, err
	}
	file, err := os.CreateTemp(dir, "picture-*")
	if err != nil {
		return outsidePicture{}, err
	}
	defer file.Close()
	size, err := pictures.write(ctx, file, body)
	if err != nil {
		_ = os.Remove(file.Name())
		return outsidePicture{}, err
	}
	return outsidePicture{file: file.Name(), kind: kind, bytes: size, until: time.Now().Add(outsidePictureKept)}, nil
}

// write writes a picture as it comes, waiting past outsideImageMaxBytes for
// the one turn of those larger, so many at once don't fill the disk.
func (pictures *outsidePictures) write(ctx context.Context, file io.Writer, body io.Reader) (int64, error) {
	size, err := io.Copy(file, io.LimitReader(body, outsideImageMaxBytes))
	if err == nil && size == outsideImageMaxBytes {
		select {
		case pictures.large <- struct{}{}:
			defer func() { <-pictures.large }()
		case <-ctx.Done():
			return size, errURLMetadataTimeout
		}
		var more int64
		more, err = io.Copy(file, io.LimitReader(body, outsidePictureMostBytes+1-size))
		size += more
	}
	if err != nil {
		return size, classifyURLMetadataFetchError(ctx, err)
	}
	if size > outsidePictureMostBytes {
		return size, outsidePictureMissing(errURLMetadataResponseTooLarge)
	}
	return size, nil
}

// folder is where the pictures lie, made as the first is read.
func (pictures *outsidePictures) folder() (string, error) {
	pictures.mu.Lock()
	defer pictures.mu.Unlock()
	if pictures.dir != "" {
		return pictures.dir, nil
	}
	dir, err := serverSpoolDir(pictures.dataDir, "outside-pictures")
	if err == nil {
		pictures.dir = filepath.Clean(dir)
	}
	return dir, err
}

// keep keeps a picture read, letting go of those over and then of the least
// lately shown until there is room.
func (pictures *outsidePictures) keep(address string, one outsidePicture) {
	pictures.mu.Lock()
	defer pictures.mu.Unlock()
	now := time.Now()
	pictures.dropLocked(address)
	one.seen = now
	pictures.kept[address], pictures.bytes = one, pictures.bytes+one.bytes
	if pictures.bytes <= outsidePicturesMostBytes && len(pictures.kept) <= outsidePicturesMost {
		return
	}
	for other, old := range pictures.kept {
		if !now.Before(old.until) {
			pictures.dropLocked(other)
		}
	}
	for (pictures.bytes > outsidePicturesMostBytes || len(pictures.kept) > outsidePicturesMost) && len(pictures.kept) > 1 {
		oldest := ""
		for other, old := range pictures.kept {
			if other != address && (oldest == "" || old.seen.Before(pictures.kept[oldest].seen)) {
				oldest = other
			}
		}
		pictures.dropLocked(oldest)
	}
}

func (pictures *outsidePictures) dropLocked(address string) {
	one, ok := pictures.kept[address]
	if !ok {
		return
	}
	delete(pictures.kept, address)
	pictures.bytes -= one.bytes
	if one.file != "" {
		_ = os.Remove(one.file)
	}
}
