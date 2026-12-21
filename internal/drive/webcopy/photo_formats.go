package webcopy

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"io"
	"strings"
)

// How pictures other than JPEG are copied (photo.go).

// svgRules copy an SVG drawing without what its program kept of it — what
// it is called and said to be, where it was saved, its scripts — and links
// to its writer's computer.
var svgRules = cutRules{start: func(_ *cut, found *element) verdict {
	if found.prefix == "sodipodi" || found.prefix == "inkscape" || found.name == "metadata" || found.name == "title" || found.name == "desc" || found.name == "script" {
		return drop
	}
	for _, attribute := range found.attributes {
		value := attribute.Value
		if attribute.Name.Space == "sodipodi" || attribute.Name.Space == "inkscape" ||
			attribute.Name.Local == "href" && !strings.HasPrefix(value, "#") && !strings.HasPrefix(value, "data:") && !safeAddress(value) {
			found.without(attribute.Name.Local)
		}
	}
	return keep
}}

// pngKept are the chunks of a PNG that say how it is drawn, its colours and
// its frames; any other stays behind, Exif written anew.
var pngKept = map[string]bool{"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, "tRNS": true, "cHRM": true, "gAMA": true, "iCCP": true,
	"sBIT": true, "sRGB": true, "cICP": true, "mDCV": true, "cLLI": true, "bKGD": true, "pHYs": true, "acTL": true, "fcTL": true, "fdAT": true}

func copyPNG(read *bufio.Reader, out io.Writer) error {
	signature := make([]byte, 8)
	if _, err := io.ReadFull(read, signature); err != nil {
		return broken(err)
	}
	if _, err := out.Write(signature); err != nil {
		return err
	}
	for {
		var head [8]byte
		if _, err := io.ReadFull(read, head[:]); err != nil {
			return broken(err)
		}
		size, kind := int64(binary.BigEndian.Uint32(head[:4])), string(head[4:])
		if size > 1<<31-1 {
			return errPicture
		}
		switch {
		case pngKept[kind]:
			if _, err := out.Write(head[:]); err != nil {
				return err
			}
			if _, err := io.CopyN(out, read, size+4); err != nil {
				return broken(err)
			}
		case kind == "eXIf" && size <= 1<<20:
			body := make([]byte, size+4)
			if _, err := io.ReadFull(read, body); err != nil {
				return broken(err)
			}
			if turned := exifOrientation(body[:size]); turned > 1 {
				if err := writePNGChunk(out, "eXIf", orientationExif(turned)); err != nil {
					return err
				}
			}
		default:
			if _, err := io.CopyN(io.Discard, read, size+4); err != nil {
				return broken(err)
			}
		}
		if kind == "IEND" {
			return nil
		}
	}
}

func writePNGChunk(out io.Writer, kind string, body []byte) error {
	written := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	written = append(append(written, kind...), body...)
	written = binary.BigEndian.AppendUint32(written, crc32.ChecksumIEEE(written[4:]))
	_, err := out.Write(written)
	return err
}

// copyGIF keeps a GIF's frames, how they follow one another and how often
// they play; its comments and what programs added stay behind.
func copyGIF(read *bufio.Reader, out io.Writer) error {
	head := make([]byte, 13)
	if _, err := io.ReadFull(read, head); err != nil {
		return broken(err)
	}
	if _, err := out.Write(head); err != nil {
		return err
	}
	if err := copyColours(read, out, head[10]); err != nil {
		return err
	}
	for {
		introducer, err := read.ReadByte()
		if err != nil {
			return broken(err)
		}
		switch introducer {
		case 0x3b:
			_, err := out.Write([]byte{0x3b})
			return err
		case 0x2c:
			frame := make([]byte, 10)
			frame[0] = 0x2c
			if _, err := io.ReadFull(read, frame[1:]); err != nil {
				return broken(err)
			}
			if _, err := out.Write(frame); err != nil {
				return err
			}
			if err := copyColours(read, out, frame[9]); err != nil {
				return err
			}
			// The smallest code size, then the frame's data.
			if _, err := io.CopyN(out, read, 1); err != nil {
				return broken(err)
			}
			if err := gifBlocks(read, out); err != nil {
				return err
			}
		case 0x21:
			label, err := read.ReadByte()
			if err != nil {
				return broken(err)
			}
			if err := gifExtension(read, out, label); err != nil {
				return err
			}
		default:
			return errPicture
		}
	}
}

// copyColours copies the colour table a GIF's flags say follows.
func copyColours(read *bufio.Reader, out io.Writer, flags byte) error {
	if flags&0x80 == 0 {
		return nil
	}
	if _, err := io.CopyN(out, read, 3<<(flags&7+1)); err != nil {
		return broken(err)
	}
	return nil
}

// gifExtension copies an extension that changes how a GIF plays — a frame's
// timing, words drawn on it, how often it loops — and leaves any other.
func gifExtension(read *bufio.Reader, out io.Writer, label byte) error {
	first := []byte(nil)
	if label == 0xff {
		size, err := read.ReadByte()
		if err != nil {
			return broken(err)
		}
		first = make([]byte, int(size)+1)
		first[0] = size
		if _, err := io.ReadFull(read, first[1:]); err != nil {
			return broken(err)
		}
	}
	kept := label == 0xf9 || label == 0x01 || bytes.HasPrefix(first, []byte("\x0bNETSCAPE2.0")) || bytes.HasPrefix(first, []byte("\x0bANIMEXTS1.0"))
	into := io.Discard
	if kept {
		into = out
		if _, err := out.Write(append([]byte{0x21, label}, first...)); err != nil {
			return err
		}
	}
	return gifBlocks(read, into)
}

// gifBlocks copies a run of data blocks with the empty one that ends it.
func gifBlocks(read *bufio.Reader, out io.Writer) error {
	for {
		size, err := read.ReadByte()
		if err != nil {
			return broken(err)
		}
		if _, err := out.Write([]byte{size}); err != nil {
			return err
		}
		if size == 0 {
			return nil
		}
		if _, err := io.CopyN(out, read, int64(size)); err != nil {
			return broken(err)
		}
	}
}

// webpKept are the chunks of a WebP that draw it: its frames, their
// transparency, how they play and its colour profile.
var webpKept = map[string]bool{"VP8 ": true, "VP8L": true, "VP8X": true, "ALPH": true, "ANIM": true, "ANMF": true, "ICCP": true}

func copyWebP(read *bufio.Reader, out io.Writer) error {
	head := make([]byte, 12)
	if _, err := io.ReadFull(read, head); err != nil {
		return broken(err)
	}
	left := int64(binary.LittleEndian.Uint32(head[4:8])) - 4
	kept, turned := heldPart{}, uint16(0)
	extended := -1
	for left >= 8 {
		var chunk [8]byte
		if _, err := io.ReadFull(read, chunk[:]); err != nil {
			return broken(err)
		}
		kind, size := string(chunk[:4]), int64(binary.LittleEndian.Uint32(chunk[4:]))
		padded, missing := size+size&1, int64(0)
		if size > left-8 || size > SourceMost {
			return errPicture
		}
		if padded > left-8 {
			// The byte that evens the last chunk, which some writers leave out.
			padded, missing = size, 1
		}
		left -= 8 + padded
		if !webpKept[kind] {
			if kind == "EXIF" && size <= 1<<20 {
				body := make([]byte, padded)
				if _, err := io.ReadFull(read, body); err != nil {
					return broken(err)
				}
				turned = exifOrientation(bytes.TrimPrefix(body[:size], []byte("Exif\x00\x00")))
			} else if _, err := io.CopyN(io.Discard, read, padded); err != nil {
				return broken(err)
			}
			continue
		}
		if kind == "VP8X" {
			extended = len(kept.Bytes()) + 8
		}
		if _, err := kept.Write(chunk[:]); err != nil {
			return err
		}
		if _, err := io.CopyN(&kept, read, padded); err != nil {
			return broken(err)
		}
		if _, err := kept.Write(make([]byte, missing)); err != nil {
			return err
		}
	}
	written := kept.Bytes()
	if extended >= 0 && extended < len(written) {
		// What the picture says it has: no more words, and Exif only if it is turned.
		written[extended] &^= 0x0c
		if turned > 1 {
			written[extended] |= 0x08
			exif := orientationExif(turned)
			written = binary.LittleEndian.AppendUint32(append(written, "EXIF"...), uint32(len(exif)))
			written = append(written, exif...)
		}
	}
	binary.LittleEndian.PutUint32(head[4:8], uint32(len(written)+4))
	if _, err := out.Write(head); err != nil {
		return err
	}
	_, err := out.Write(written)
	return err
}
