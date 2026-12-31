// Package filetraces takes out of a file, as it goes to someone else, what it
// says of who made it: where and when a photo was taken and with what, an
// office document's writers and company and the names on its comments and
// changes, a drawing's place on its maker's computer. What the file shows and
// says stays as it is, to be worked on by whoever gets it. The file itself is
// never changed: its bytes are read, and what goes out is written of them.
//
// A file it can't tell this of, or can't read, goes as it is and says it may
// still name its maker (Said.MayName), as one of a kind that does it does not
// clean — a PDF, an older office or Hangul document.
package filetraces

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	"leafen.org/leafen/internal/filetext"
)

const (
	// sourceMost is the largest a part of a picture says it is, and heldMost
	// the most of a file or of one part put together in memory.
	sourceMost = filetext.MaxSourceBytes
	heldMost   = 64 << 20
)

// ErrTooLarge is what is past what this package reads or holds of a file.
var ErrTooLarge = errors.New("filetraces: the file is too large to read")

// errUnread is a file written as this package doesn't read.
var errUnread = errors.New("filetraces: the file can't be read")

// Said is what there is to tell of a file that goes out.
type Said struct {
	// MayName says it may still hold who made it.
	MayName bool `json:"mayName,omitzero"`
	// HiddenSheets and HiddenSlides are how many of a workbook's or a deck's
	// its maker hid, and HiddenWords says a document has some: they go along.
	HiddenSheets int  `json:"hiddenSheets,omitzero"`
	HiddenSlides int  `json:"hiddenSlides,omitzero"`
	HiddenWords  bool `json:"hiddenWords,omitzero"`
}

// Copy is a file as it goes out. The same file gives the same bytes each
// time it is written.
type Copy struct {
	Said
	Bytes  int64
	SHA256 string

	source *readerAt
	write  func(copied *Copy, out io.Writer) error
}

// Look reads a file through and says how it goes out. author stands where a
// comment or a change names who wrote it. An error is the file's own reading
// that failed, or ctx's end: a file this package can't make out goes as it is.
func Look(ctx context.Context, file io.ReaderAt, size int64, author string) (*Copy, error) {
	source := &readerAt{ctx: ctx, file: file, size: size}
	head := make([]byte, min(size, 4096))
	if _, err := source.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	copied := &Copy{source: source, write: howToWrite(head, size, author)}
	if copied.write != nil {
		if copied.measure() == nil {
			return copied, nil
		}
		if source.failed != nil {
			return nil, source.failed
		}
	}
	mayName := copied.write != nil || namesItsMaker(head)
	*copied = Copy{Said: Said{MayName: mayName}, source: source, write: writeAsIs}
	return copied, copied.measure()
}

// WriteTo writes the file as it goes out.
func (copied *Copy) WriteTo(out io.Writer) (int64, error) {
	counted := &counter{out: out}
	said := copied.Said
	err := copied.write(copied, counted)
	copied.Said = said
	if copied.source.failed != nil {
		err = copied.source.failed
	}
	return counted.bytes, err
}

// measure writes it to nowhere, for what it says and how large it is.
func (copied *Copy) measure() error {
	sum := sha256.New()
	counted := &counter{out: sum}
	if err := copied.write(copied, counted); err != nil {
		return err
	}
	copied.Bytes, copied.SHA256 = counted.bytes, hex.EncodeToString(sum.Sum(nil))
	return nil
}

// howToWrite is how a file of a kind is written, by how it begins; nil for
// one that goes as it is.
func howToWrite(head []byte, size int64, author string) func(*Copy, io.Writer) error {
	starts := func(with string) bool { return bytes.HasPrefix(head, []byte(with)) }
	switch kind := KindOfPicture(head); kind {
	case PictureJPEG, PicturePNG, PictureGIF, PictureWebP:
		return func(copied *Copy, out io.Writer) error { return CopyPicture(kind, copied.source.all(), out) }
	case PictureSVG:
		return func(copied *Copy, out io.Writer) error {
			_, err := editXML(copied.source.all(), out, wordsRules(&copied.Said, author))
			return err
		}
	}
	switch {
	case starts("PK\x03\x04"):
		return func(copied *Copy, out io.Writer) error {
			return cleanDocument(copied.source, size, out, author, &copied.Said, 0)
		}
	case size <= heldMost && isMedia(head):
		return func(copied *Copy, out io.Writer) error {
			cleaned, err := CleanMedia(copied.source.all())
			if err == nil && len(cleaned) == 0 {
				err = errUnread
			}
			if err != nil {
				return err
			}
			_, err = out.Write(cleaned)
			return err
		}
	}
	return nil
}

// isMedia says whether a file begins as a film, a sound or a photo written
// in the ISO media form (HEIC, AVIF) does.
func isMedia(head []byte) bool {
	starts := func(with string) bool { return bytes.HasPrefix(head, []byte(with)) }
	return len(head) >= 12 && (string(head[4:8]) == "ftyp" || starts("RIFF") && string(head[8:12]) == "WAVE") ||
		starts("ID3") || starts("fLaC") || starts("\x1a\x45\xdf\xa3") || len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0
}

// namesItsMaker says whether a kind of file that goes as it is keeps who made
// it: a PDF, an older office or Hangul document, a rich text one, a photo as
// a camera or a program wrote it, and an archive, which may hold any of them.
func namesItsMaker(head []byte) bool {
	for _, begins := range []string{"%PDF", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1", "{\\rtf", "II*\x00", "MM\x00*", "8BPS", "PK", "Rar!", "7z\xbc\xaf", "HWP Document File"} {
		if bytes.HasPrefix(head, []byte(begins)) {
			return true
		}
	}
	return isMedia(head)
}

func writeAsIs(copied *Copy, out io.Writer) error {
	_, err := io.Copy(out, copied.source.all())
	return err
}

// readerAt reads the file while its context lasts, and keeps what its
// reading failed with: what a file is written like and what a disk answers
// are told apart by it.
type readerAt struct {
	ctx    context.Context
	file   io.ReaderAt
	size   int64
	failed error
}

func (source *readerAt) ReadAt(into []byte, at int64) (int, error) {
	if err := source.ctx.Err(); err != nil {
		source.failed = err
		return 0, err
	}
	count, err := source.file.ReadAt(into, at)
	if err != nil && !errors.Is(err, io.EOF) {
		source.failed = err
	}
	return count, err
}

func (source *readerAt) all() io.Reader { return io.NewSectionReader(source, 0, source.size) }

// counter counts what is written.
type counter struct {
	out   io.Writer
	bytes int64
}

func (counted *counter) Write(written []byte) (int, error) {
	count, err := counted.out.Write(written)
	counted.bytes += int64(count)
	return count, err
}

// heldBytes is what is put together in memory before it is written: no more
// of it than heldMost.
type heldBytes struct{ buffer bytes.Buffer }

func (held *heldBytes) Write(written []byte) (int, error) {
	if held.buffer.Len()+len(written) > heldMost {
		return 0, ErrTooLarge
	}
	return held.buffer.Write(written)
}

func (held *heldBytes) Bytes() []byte { return held.buffer.Bytes() }
