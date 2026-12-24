// Package webcopy makes, of an office or a Hangul file published to the web,
// the copy its page there is drawn from. Who reads a published file reads it
// with no sign-in, and their browser is given bytes to draw: the copy holds
// what the page shows and nothing else of the file.
//
// A copy isn't the file with some things taken out. It is made anew, from the
// main part outwards: only the kinds of parts the readers draw are followed,
// only the parts something kept still points to come along, and of each only
// what is known is written. What a file holds that this package has never
// heard of stays behind by itself.
//
// Whoever has the address can have a copy made, so what one costs is bounded
// whatever the file says of itself, and a part that can't be read is an error,
// never a part passed on as it was. The file itself is never the answer.
package webcopy

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"leafen.org/leafen/internal/filetext"
)

// Rules is the number of the rules copies are made by. A copy kept by an
// earlier number is made again: it goes up whenever a copy leaves out more,
// or is made of more kinds of files.
const Rules = 7

const (
	// SourceMost is the largest file copied, the most a file's words are
	// read of (filetext).
	SourceMost = filetext.MaxSourceBytes
	// unpackedMost is the most read of a file's parts unpacked, one read
	// twice counted twice, and timeMost how long making a copy takes.
	unpackedMost = 8 * SourceMost
	timeMost     = 60 * time.Second
	// copyMost is the largest copy made.
	copyMost = 2 * SourceMost
	// entriesMost is the most entries a file's archive may have, and
	// heldMost the most of one part put together in memory.
	entriesMost = 20000
	heldMost    = 64 << 20
)

var (
	// ErrUnsupported is what a kind of file, or one written as this package
	// doesn't read, is refused with.
	ErrUnsupported = errors.New("webcopy: no copy is made of this file")
	// ErrNothing is what a file with nothing to show is refused with: every
	// sheet or slide hidden, or none of those asked for there.
	ErrNothing = errors.New("webcopy: the file has nothing to show")
	// ErrTooLarge is what a file past the limits is refused with.
	ErrTooLarge = errors.New("webcopy: the file is too large to copy")
)

// Asked is what of a file its copy is to hold.
type Asked struct {
	// Sheets are a workbook's, by name; none for every one it shows. One the
	// workbook hides stays out even where it is named.
	Sheets []string
}

// Made is what there is to say of a copy.
type Made struct {
	// Blanks are the cells in view that a formula fills and that are blank in
	// the copy: the file keeps no value of them, as one a program made and no
	// editor has saved keeps none.
	Blanks int
	// Uncropped are the pictures the file crops where it draws them that the
	// copy holds whole, as none but PNG and JPEG pictures are cut (crop.go).
	Uncropped int
}

// Make writes the copy of the file in source, of size bytes, to out. A copy
// that failed is not to be read: what was written of it is let go.
func Make(ctx context.Context, source io.ReaderAt, size int64, asked Asked, out io.Writer) (said Made, err error) {
	if size > SourceMost {
		return Made{}, ErrTooLarge
	}
	ctx, stop := context.WithTimeout(ctx, timeMost)
	defer stop()
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("webcopy: the copying failed: %v", recovered)
		}
	}()
	archive, err := zip.NewReader(source, size)
	if err != nil {
		return Made{}, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	parts, err := partsOf(archive)
	if err != nil {
		return Made{}, err
	}
	allowed, bounded := &allowance{ctx: ctx, left: unpackedMost}, &boundedWriter{out, copyMost}
	if isHangul(allowed, parts) {
		return copyHangul(allowed, parts, bounded)
	}
	made, err := openOffice(allowed, parts, bounded)
	if err != nil {
		return Made{}, err
	}
	switch made.kind {
	case "xlsx":
		err = made.workbook(asked.Sheets)
	case "pptx":
		err = made.deck()
	case "docx":
		err = made.document()
	default:
		err = ErrUnsupported
	}
	if err != nil {
		return Made{}, err
	}
	return made.said, made.close()
}

// boundedWriter writes so much and no more.
type boundedWriter struct {
	into io.Writer
	left int64
}

func (writer *boundedWriter) Write(written []byte) (int, error) {
	if writer.left -= int64(len(written)); writer.left < 0 {
		return 0, ErrTooLarge
	}
	return writer.into.Write(written)
}

// heldPart is one part put together in memory before it is written: no more
// of it than heldMost. It reads nothing in itself, so that what copies into
// it writes through Write.
type heldPart struct{ buffer bytes.Buffer }

func (part *heldPart) Write(written []byte) (int, error) {
	if part.buffer.Len()+len(written) > heldMost {
		return 0, ErrTooLarge
	}
	return part.buffer.Write(written)
}

func (part *heldPart) Bytes() []byte { return part.buffer.Bytes() }

func (part *heldPart) Reset() { part.buffer.Reset() }

// allowance is what reading a file may still take.
type allowance struct {
	ctx  context.Context
	left int64
}

// reader reads from source while the allowance lasts.
func (allowed *allowance) reader(source io.Reader) io.Reader {
	return &allowedReader{allowed, source}
}

type allowedReader struct {
	allowed *allowance
	source  io.Reader
}

func (reading *allowedReader) Read(into []byte) (int, error) {
	if err := reading.allowed.ctx.Err(); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrTooLarge, err)
	}
	if reading.allowed.left <= 0 {
		return 0, ErrTooLarge
	}
	count, err := reading.source.Read(into[:min(int64(len(into)), reading.allowed.left)])
	reading.allowed.left -= int64(count)
	return count, err
}
