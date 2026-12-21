package webcopy

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"io"

	"leafen.org/leafen/internal/drive/thumbs"
)

// How a cropped picture is cut (crop.go): read to its pixels, the part that
// shows taken, and written again as what it was — a PNG to the same
// pixels, a JPEG at the quality it was kept at, or finer — with its colour
// profile and how its colours are to be read, and nothing a camera or a
// program wrote of it.

const (
	// pixelsMost is the most pixels of a picture cut, and decodedMost the
	// most its pixels take read, a PNG's or a JPEG's; cutPixelsMost is the
	// most of all pictures cut for one copy. Past them a picture is copied
	// whole.
	pixelsMost    = 24_000_000
	decodedMost   = 4 * pixelsMost
	cutPixelsMost = 50_000_000
	// cutQualityLeast is the least quality a JPEG picture is written again
	// at, which one kept at less loses little more by.
	cutQualityLeast = 95
)

// pictureFacts are what the beginning of a picture says of it: its kind and
// size, and whether it can be cut.
type pictureFacts struct {
	kind pictureKind
	size image.Point
	cuts bool
}

// factsOf reads a picture's facts once.
func (file *office) factsOf(name string) *pictureFacts {
	if known := file.facts[name]; known != nil {
		return known
	}
	facts := &pictureFacts{}
	file.facts[name] = facts
	content, err := file.open(name)
	if err != nil {
		return facts
	}
	defer content.Close()
	read := bufio.NewReaderSize(content, 64<<10)
	head, _ := read.Peek(pictureHead)
	switch facts.kind = kindOfPicture(head); facts.kind {
	case picturePNG:
		facts.size, facts.cuts = pngFacts(read)
	case pictureJPEG:
		facts.size, facts.cuts = jpegFacts(read)
	}
	pixels := int64(facts.size.X) * int64(facts.size.Y)
	facts.cuts = facts.cuts && pixels > 0 && pixels <= pixelsMost
	return facts
}

// pngFacts reads a PNG's size, and whether it is one picture that stands
// as it is kept and whose pixels can be read in the room there is.
func pngFacts(read *bufio.Reader) (image.Point, bool) {
	if _, err := read.Discard(8); err != nil {
		return image.Point{}, false
	}
	size, perPixel := image.Point{}, int64(0)
	for {
		var head [8]byte
		if _, err := io.ReadFull(read, head[:]); err != nil {
			return size, false
		}
		length, kind := int64(binary.BigEndian.Uint32(head[:4])), string(head[4:])
		switch kind {
		case "IHDR":
			body := make([]byte, 13)
			if length != 13 || readAll(read, body) != nil {
				return size, false
			}
			size = image.Pt(int(binary.BigEndian.Uint32(body[:4])), int(binary.BigEndian.Uint32(body[4:8])))
			perPixel = map[byte]int64{0: 1, 3: 1}[body[9]]
			if perPixel == 0 {
				perPixel = 4
			}
			if body[8] == 16 {
				perPixel *= 2
			}
		case "acTL":
			// It moves: its frames would be cut each.
			return size, false
		case "eXIf":
			body := make([]byte, min(length, 1<<20))
			if readAll(read, body) != nil || length > 1<<20 || exifOrientation(body) > 1 {
				return size, false
			}
			length -= int64(len(body))
		case "IDAT":
			return size, perPixel > 0 && int64(size.X)*int64(size.Y)*perPixel <= decodedMost
		}
		if kind == "IHDR" {
			length = 0
		}
		if _, err := read.Discard(int(min(length+4, 1<<31-1))); err != nil {
			return size, false
		}
	}
}

func readAll(read io.Reader, into []byte) error {
	_, err := io.ReadFull(read, into)
	return err
}

// jpegFacts reads a JPEG's size, and whether it is drawn in the colours it
// is read as, stands as it is kept and is of a coding that can be read.
func jpegFacts(read *bufio.Reader) (image.Point, bool) {
	if _, err := read.Discard(2); err != nil {
		return image.Point{}, false
	}
	for {
		marker, err := jpegMarker(read)
		if err != nil || marker == 0xd9 || marker == 0xda {
			return image.Point{}, false
		}
		if marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		var size [2]byte
		if readAll(read, size[:]) != nil || binary.BigEndian.Uint16(size[:]) < 2 {
			return image.Point{}, false
		}
		body := make([]byte, binary.BigEndian.Uint16(size[:])-2)
		if readAll(read, body) != nil {
			return image.Point{}, false
		}
		switch {
		case marker == 0xe1 && bytes.HasPrefix(body, []byte("Exif\x00\x00")) && exifOrientation(body[6:]) > 1:
			return image.Point{}, false
		case marker == 0xc0 || marker == 0xc1 || marker == 0xc2:
			if len(body) < 6 {
				return image.Point{}, false
			}
			size := image.Pt(int(binary.BigEndian.Uint16(body[3:5])), int(binary.BigEndian.Uint16(body[1:3])))
			// Its pixels read take what the drive's small pictures count them
			// to: one whose pixels come in passes holds them five times over.
			perPixel, _ := thumbs.FrameBytes(marker, body)
			// Eight bits, and grey or three colours: four are printers' inks, read here as no browser reads them.
			return size, body[0] == 8 && (body[5] == 1 || body[5] == 3) && float64(size.X)*float64(size.Y)*perPixel <= decodedMost
		case marker >= 0xc3 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc:
			return image.Point{}, false
		}
	}
}

// cutPicture writes the picture a crop is cut to.
func (file *office) cutPicture(made *pictureCut, out io.Writer) error {
	kept := heldPart{}
	quality := 0
	err := file.reading(made.from, func(read *bufio.Reader) (err error) {
		if made.kind == picturePNG {
			return pngCarried(read, &kept)
		}
		quality, err = jpegCarried(read, &kept)
		return err
	})
	if err != nil {
		return err
	}
	var pixels image.Image
	err = file.reading(made.from, func(read *bufio.Reader) (err error) {
		if made.kind == picturePNG {
			pixels, err = png.Decode(read)
		} else {
			pixels, err = jpeg.Decode(read)
		}
		return err
	})
	if left := file.allowed; left.left <= 0 || left.ctx.Err() != nil {
		return ErrTooLarge
	}
	if err != nil {
		return broken(err)
	}
	cuts, ok := pixels.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok || pixels.Bounds().Size() != made.size {
		return errPicture
	}
	shown := cuts.SubImage(made.box.Add(pixels.Bounds().Min))
	written := heldPart{}
	// The signature and the head, then how the colours are read, then the
	// pixels; of a JPEG, its start, then those, then the rest.
	head := 8 + 25
	if made.kind == picturePNG {
		err = (&png.Encoder{CompressionLevel: png.DefaultCompression}).Encode(&written, shown)
	} else {
		head = 2
		err = jpeg.Encode(&written, shown, &jpeg.Options{Quality: max(quality, cutQualityLeast)})
	}
	if err != nil {
		return broken(err)
	}
	for _, each := range [][]byte{written.Bytes()[:head], kept.Bytes(), written.Bytes()[head:]} {
		if _, err := out.Write(each); err != nil {
			return err
		}
	}
	return nil
}

// reading reads a part of the file through a reader of its own.
func (file *office) reading(name string, read func(*bufio.Reader) error) error {
	content, err := file.open(name)
	if err != nil {
		return err
	}
	defer content.Close()
	return read(bufio.NewReaderSize(content, 64<<10))
}

// pngCarried are a PNG's chunks before its pixels that say how its colours
// are read and how large it is drawn, written as they were.
func pngCarried(read *bufio.Reader, out io.Writer) error {
	if _, err := read.Discard(8); err != nil {
		return broken(err)
	}
	for {
		var head [8]byte
		if _, err := io.ReadFull(read, head[:]); err != nil {
			return broken(err)
		}
		size, kind := int64(binary.BigEndian.Uint32(head[:4])), string(head[4:])
		switch {
		case kind == "IDAT":
			return nil
		case pngColours[kind] && size <= 1<<24:
			if _, err := out.Write(head[:]); err != nil {
				return err
			}
			if _, err := io.CopyN(out, read, size+4); err != nil {
				return broken(err)
			}
		default:
			if _, err := io.CopyN(io.Discard, read, size+4); err != nil {
				return broken(err)
			}
		}
	}
}

// pngColours are the chunks a PNG written again keeps of the one it was:
// those the writer leaves out that say how its colours are read and how large
// it is drawn. Its palette and transparency are written with its pixels.
var pngColours = map[string]bool{"cHRM": true, "gAMA": true, "iCCP": true, "sRGB": true, "cICP": true, "mDCV": true, "cLLI": true, "pHYs": true}

// jpegCarried are a JPEG's markers before its picture that say how its
// colours are read — JFIF's and its colour profile — written as they are to
// be kept, and the quality its picture was kept at, as near as it says.
func jpegCarried(read *bufio.Reader, out io.Writer) (int, error) {
	if _, err := read.Discard(2); err != nil {
		return 0, broken(err)
	}
	quality := 0
	for {
		marker, err := jpegMarker(read)
		if err != nil {
			return 0, err
		}
		if marker == 0xda || marker == 0xd9 {
			return quality, nil
		}
		if marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		var size [2]byte
		if _, err := io.ReadFull(read, size[:]); err != nil || binary.BigEndian.Uint16(size[:]) < 2 {
			return 0, errPicture
		}
		body := make([]byte, binary.BigEndian.Uint16(size[:])-2)
		if _, err := io.ReadFull(read, body); err != nil {
			return 0, broken(err)
		}
		switch {
		case marker == 0xdb:
			quality = max(quality, jpegQuality(body))
		case marker == 0xe0 || marker == 0xe2:
			if kept, ok := jpegSegment(marker, body); ok {
				if err := writeJPEGSegment(out, marker, kept); err != nil {
					return 0, err
				}
			}
		}
	}
}

// jpegQuality is the quality, 1 to 100, of the brightness table among those
// a DQT marker holds, by how far it is the usual table scaled; 0 if it holds
// none.
func jpegQuality(body []byte) int {
	usual := 0
	for _, each := range usualBrightness {
		usual += int(each)
	}
	for len(body) > 0 {
		wide, which := body[0]>>4 == 1, body[0]&0x0f
		step := 1 + 64*(1+int(body[0]>>4))
		if body[0]>>4 > 1 || len(body) < step {
			return 0
		}
		if which == 0 {
			sum := 0
			for at := range 64 {
				if wide {
					sum += int(binary.BigEndian.Uint16(body[1+2*at:]))
				} else {
					sum += int(body[1+at])
				}
			}
			scale := float64(sum) * 100 / float64(usual)
			if scale <= 100 {
				return max(1, min(100, int((200-scale)/2+0.5)))
			}
			return max(1, min(100, int(5000/scale+0.5)))
		}
		body = body[step:]
	}
	return 0
}

// usualBrightness is the brightness quantization table JPEG's standard gives,
// which writers scale for a quality.
var usualBrightness = [64]byte{
	16, 11, 12, 14, 12, 10, 16, 14, 13, 14, 18, 17, 16, 19, 24, 40, 26, 24, 22, 22, 24, 49, 35, 37, 29, 40, 58, 51, 61, 60, 57, 51,
	56, 55, 64, 72, 92, 78, 64, 68, 87, 69, 55, 56, 80, 109, 81, 87, 95, 98, 103, 104, 103, 62, 77, 113, 121, 112, 100, 120, 92, 101, 103, 99,
}
