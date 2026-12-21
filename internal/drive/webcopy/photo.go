package webcopy

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
)

// A picture is copied as what it shows. What a camera or a program wrote of
// it stays behind — where and when a photo was taken, by whom and with what,
// the smaller pictures kept with it and whatever follows its end — and its
// colour profile and which way up it stands come along, as they change how
// it looks. Of a kind whose writing this package can't tell from its picture,
// or one that can't be read, the copy has an empty part in its place: a
// browser draws none of those on the page either, and shows the same.

// pictureKind is how a picture is copied.
type pictureKind int

const (
	// notPicture is a part that isn't a picture.
	notPicture pictureKind = iota
	// pictureEmpty is written with nothing in it.
	pictureEmpty
	// pictureWhole is copied as it is: a kind that keeps nothing of the sort.
	pictureWhole
	pictureJPEG
	picturePNG
	pictureGIF
	pictureWebP
	pictureSVG
	// pictureAVIF is written in the ISO media form, its Exif and XMP blanked (isobmff.go).
	pictureAVIF
)

// pictureHead is how much of a picture tells its kind.
const pictureHead = 64

var errPicture = errors.New("webcopy: a picture can't be read")

// broken is what a picture's reading failed with: the copy's own limits as
// they are, anything else as a picture that can't be read.
func broken(err error) error {
	if errors.Is(err, ErrTooLarge) {
		return err
	}
	return errPicture
}

// kindOfPicture tells a picture's kind by how it begins.
func kindOfPicture(head []byte) pictureKind {
	starts := func(with string) bool { return bytes.HasPrefix(head, []byte(with)) }
	switch {
	case starts("\xff\xd8\xff"):
		return pictureJPEG
	case starts("\x89PNG\r\n\x1a\n"):
		return picturePNG
	case starts("GIF87a"), starts("GIF89a"):
		return pictureGIF
	case starts("RIFF") && len(head) >= 12 && string(head[8:12]) == "WEBP":
		return pictureWebP
	case isAVIF(head):
		return pictureAVIF
	// A bitmap, a Windows metafile with its header or without, an enhanced one, and an icon.
	case starts("BM"), starts("\xd7\xcd\xc6\x9a"), starts("\x01\x00\x09\x00"), starts("\x02\x00\x09\x00"), starts("\x00\x00\x01\x00"),
		starts("\x01\x00\x00\x00") && len(head) >= 44 && string(head[40:44]) == " EMF":
		return pictureWhole
	}
	// A drawing written as words: a picture in SVG.
	words := bytes.TrimLeft(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")), " \t\r\n")
	if bytes.HasPrefix(words, []byte("<svg")) || bytes.HasPrefix(words, []byte("<?xml")) {
		return pictureSVG
	}
	return pictureEmpty
}

// isAVIF says whether a picture begins as an AVIF one does: a file type box
// that names AVIF among its brands.
func isAVIF(head []byte) bool {
	if len(head) < 16 || string(head[4:8]) != "ftyp" {
		return false
	}
	end := min(len(head), int(binary.BigEndian.Uint32(head)))
	return end > 8 && hasBrand(head[8:end], []string{"avif", "avis"})
}

// copyPicture writes a picture of a kind as it is to be copied.
func copyPicture(kind pictureKind, source io.Reader, out io.Writer) error {
	read := bufio.NewReaderSize(source, 64<<10)
	switch kind {
	case pictureJPEG:
		return copyJPEG(read, out)
	case picturePNG:
		return copyPNG(read, out)
	case pictureGIF:
		return copyGIF(read, out)
	case pictureWebP:
		return copyWebP(read, out)
	case pictureSVG:
		if _, err := cutPart(read, out, svgRules); err != nil {
			return broken(err)
		}
		return nil
	case pictureWhole:
		_, err := io.Copy(out, read)
		return err
	case pictureAVIF:
		data, err := io.ReadAll(io.LimitReader(read, heldMost+1))
		if err != nil {
			return broken(err)
		}
		if len(data) > heldMost {
			return ErrTooLarge
		}
		if !cleanISO(data) {
			return errPicture
		}
		_, err = out.Write(data)
		return err
	}
	return nil
}

// copyJPEG keeps a JPEG's markers that say how it is drawn, its colour
// profile and Adobe's colour transform; of its Exif only which way up it
// stands.
func copyJPEG(read *bufio.Reader, out io.Writer) error {
	if _, err := read.Discard(2); err != nil {
		return broken(err)
	}
	if _, err := out.Write([]byte{0xff, 0xd8}); err != nil {
		return err
	}
	for pending := byte(0); ; {
		marker, err := pending, error(nil)
		if pending == 0 {
			if marker, err = jpegMarker(read); err != nil {
				return err
			}
		}
		pending = 0
		switch {
		case marker == 0xd9:
			// What a phone keeps after the end — more pictures, a film — stays there.
			_, err = out.Write([]byte{0xff, 0xd9})
			return err
		case marker == 0x01 || marker >= 0xd0 && marker <= 0xd7:
			if _, err := out.Write([]byte{0xff, marker}); err != nil {
				return err
			}
			continue
		}
		var size [2]byte
		if _, err := io.ReadFull(read, size[:]); err != nil {
			return broken(err)
		}
		if binary.BigEndian.Uint16(size[:]) < 2 {
			return errPicture
		}
		body := make([]byte, binary.BigEndian.Uint16(size[:])-2)
		if _, err := io.ReadFull(read, body); err != nil {
			return broken(err)
		}
		if kept, ok := jpegSegment(marker, body); ok {
			if err := writeJPEGSegment(out, marker, kept); err != nil {
				return err
			}
		}
		if marker == 0xda {
			if pending, err = copyScan(read, out); err != nil {
				return err
			}
		}
	}
}

// jpegMarker reads the next marker, past the bytes that pad one.
func jpegMarker(read *bufio.Reader) (byte, error) {
	first, err := read.ReadByte()
	if err != nil {
		return 0, broken(err)
	}
	if first != 0xff {
		return 0, errPicture
	}
	for {
		marker, err := read.ReadByte()
		if err != nil {
			return 0, broken(err)
		}
		if marker != 0xff {
			return marker, nil
		}
	}
}

// jpegSegment is what stays of a segment, and whether any of it does.
func jpegSegment(marker byte, body []byte) ([]byte, bool) {
	starts := func(with string) bool { return bytes.HasPrefix(body, []byte(with)) }
	switch {
	case marker == 0xe0 && starts("JFIF\x00") && len(body) >= 14:
		// Its own small picture stays behind.
		return append(bytes.Clone(body[:12]), 0, 0), true
	case marker == 0xe1 && starts("Exif\x00\x00"):
		if turned := exifOrientation(body[6:]); turned > 1 {
			return append([]byte("Exif\x00\x00"), orientationExif(turned)...), true
		}
		return nil, false
	case marker == 0xe2:
		return body, starts("ICC_PROFILE\x00")
	case marker == 0xee:
		return body, starts("Adobe")
	case marker >= 0xe0 && marker <= 0xef, marker == 0xfe:
		return nil, false
	}
	return body, true
}

func writeJPEGSegment(out io.Writer, marker byte, body []byte) error {
	head := []byte{0xff, marker, 0, 0}
	binary.BigEndian.PutUint16(head[2:], uint16(len(body)+2))
	if _, err := out.Write(head); err != nil {
		return err
	}
	_, err := out.Write(body)
	return err
}

// copyScan copies a scan's coded data, and answers the marker after it.
func copyScan(read *bufio.Reader, out io.Writer) (byte, error) {
	written := bufio.NewWriterSize(out, 64<<10)
	for {
		coded, err := read.ReadSlice(0xff)
		if errors.Is(err, bufio.ErrBufferFull) {
			if _, err := written.Write(coded); err != nil {
				return 0, err
			}
			continue
		}
		if err != nil {
			return 0, broken(err)
		}
		if _, err := written.Write(coded[:len(coded)-1]); err != nil {
			return 0, err
		}
		next, err := read.ReadByte()
		for err == nil && next == 0xff {
			next, err = read.ReadByte()
		}
		if err != nil {
			return 0, broken(err)
		}
		if next != 0 && (next < 0xd0 || next > 0xd7) {
			return next, written.Flush()
		}
		if _, err := written.Write([]byte{0xff, next}); err != nil {
			return 0, err
		}
	}
}

// exifOrientation is which way up Exif's picture stands (1 to 8), 0 where it
// doesn't say.
func exifOrientation(tiff []byte) uint16 {
	if len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	at := int(order.Uint32(tiff[4:8]))
	if order.Uint16(tiff[2:4]) != 42 || at < 8 || at > len(tiff)-2 {
		return 0
	}
	for entry, count := at+2, int(order.Uint16(tiff[at:])); count > 0 && entry+12 <= len(tiff); entry, count = entry+12, count-1 {
		if order.Uint16(tiff[entry:]) == 0x0112 && order.Uint16(tiff[entry+2:]) == 3 {
			if turned := order.Uint16(tiff[entry+8:]); turned >= 1 && turned <= 8 {
				return turned
			}
			return 0
		}
	}
	return 0
}

// orientationExif is Exif that says which way up a picture stands and
// nothing else.
func orientationExif(turned uint16) []byte {
	return []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, byte(turned >> 8), byte(turned), 0, 0, 0, 0, 0, 0}
}
