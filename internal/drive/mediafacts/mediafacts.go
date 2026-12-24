// Package mediafacts reads what a picture or a film says of itself: its
// size, when and with what it was taken (EXIF), where, and how long it runs —
// what Google's Drive API gives as imageMediaMetadata and videoMediaMetadata.
// It reads the parts of a file that say so and none of the picture, at most
// partMost of each, and trusts nothing in them: a file that says nonsense
// gives what could be read.
package mediafacts

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
)

// partMost is the most read of one part of a file: a head, a box.
const partMost = 8 << 20

// Facts are a file's, each nil where it says none.
type Facts struct {
	Image map[string]any `json:"image,omitempty"`
	Video map[string]any `json:"video,omitempty"`
}

// Reads says whether files of a type are read.
func Reads(mimeType string) bool {
	switch mimeType {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/heic", "image/heif", "image/avif", "image/tiff",
		"video/mp4", "video/quicktime", "video/x-m4v", "video/webm", "video/x-matroska":
		return true
	}
	return false
}

var errShort = errors.New("mediafacts: the file ends early")

// source reads a file's parts.
type source struct {
	from io.ReaderAt
	size int64
}

func (file source) part(at, length int64) ([]byte, error) {
	if at < 0 || length < 0 || length > partMost || at > file.size || length > file.size-at {
		return nil, errShort
	}
	buffer := make([]byte, length)
	if _, err := file.from.ReadAt(buffer, at); err != nil && err != io.EOF {
		return nil, err
	}
	return buffer, nil
}

// Read reads a file's facts. An error is one of reading it, not of what it says.
func Read(from io.ReaderAt, size int64, mimeType string) (Facts, error) {
	file := &watching{from: from}
	facts := read(source{from: file, size: size}, mimeType)
	return facts, file.failed
}

// watching keeps a failure to read apart from a file's nonsense.
type watching struct {
	from   io.ReaderAt
	failed error
}

func (file *watching) ReadAt(buffer []byte, at int64) (int, error) {
	n, err := file.from.ReadAt(buffer, at)
	if err != nil && err != io.EOF && err != errShort {
		file.failed = err
	}
	return n, err
}

func read(file source, mimeType string) Facts {
	head, err := file.part(0, min(file.size, 64))
	if err != nil || len(head) < 12 {
		return Facts{}
	}
	switch {
	case head[0] == 0xFF && head[1] == 0xD8:
		return Facts{Image: jpeg(file)}
	case string(head[:8]) == "\x89PNG\r\n\x1a\n":
		return Facts{Image: png(file)}
	case string(head[:4]) == "GIF8":
		return Facts{Image: sized(int(binary.LittleEndian.Uint16(head[6:])), int(binary.LittleEndian.Uint16(head[8:])))}
	case string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return Facts{Image: webp(file)}
	case string(head[:4]) == "II*\x00" || string(head[:4]) == "MM\x00*":
		text, err := file.part(0, min(file.size, partMost))
		if err != nil {
			return Facts{}
		}
		return Facts{Image: exif(text, sized(0, 0))}
	case string(head[4:8]) == "ftyp" && strings.HasPrefix(mimeType, "image/"):
		return Facts{Image: heif(file)}
	case string(head[:4]) == "\x1A\x45\xDF\xA3":
		return Facts{Video: matroska(file)}
	case strings.HasPrefix(mimeType, "video/"):
		return Facts{Video: movie(file)}
	}
	return Facts{}
}

// sized are the facts of a picture of a size, none where it has none.
func sized(width, height int) map[string]any {
	facts := map[string]any{}
	if width > 0 && height > 0 {
		facts["width"], facts["height"] = width, height
	}
	return facts
}

// jpeg reads a JPEG's markers up to its picture.
func jpeg(file source) map[string]any {
	facts := map[string]any{}
	for at, read := int64(2), 0; read < boxesMost; read++ {
		mark, err := file.part(at, 4)
		if err != nil || mark[0] != 0xFF {
			return facts
		}
		kind, length := mark[1], int64(binary.BigEndian.Uint16(mark[2:]))
		switch {
		case kind == 0xFF:
			at++
			continue
		case kind == 0xDA || kind == 0xD9 || length < 2:
			return facts
		case kind == 0xE1:
			if part, err := file.part(at+4, length-2); err == nil && strings.HasPrefix(string(part), "Exif\x00\x00") {
				facts = exif(part[6:], facts)
			}
		case kind >= 0xC0 && kind <= 0xCF && kind != 0xC4 && kind != 0xC8 && kind != 0xCC:
			if part, err := file.part(at+4, 5); err == nil {
				for name, value := range sized(int(binary.BigEndian.Uint16(part[3:])), int(binary.BigEndian.Uint16(part[1:]))) {
					facts[name] = value
				}
			}
			return facts
		}
		at += 2 + length
	}
	return facts
}

// png reads a PNG's size and its EXIF, up to its picture.
func png(file source) map[string]any {
	facts := map[string]any{}
	for at, read := int64(8), 0; read < boxesMost; read++ {
		head, err := file.part(at, 8)
		if err != nil {
			return facts
		}
		length := int64(binary.BigEndian.Uint32(head))
		switch string(head[4:]) {
		case "IHDR":
			if part, err := file.part(at+8, 8); err == nil {
				facts = sized(int(binary.BigEndian.Uint32(part)), int(binary.BigEndian.Uint32(part[4:])))
			}
		case "eXIf":
			if part, err := file.part(at+8, length); err == nil {
				facts = exif(part, facts)
			}
		case "IEND":
			return facts
		}
		at += 12 + length
	}
	return facts
}

// webp reads a WebP's size and its EXIF.
func webp(file source) map[string]any {
	facts := map[string]any{}
	for at, read := int64(12), 0; read < boxesMost; read++ {
		head, err := file.part(at, 8)
		if err != nil {
			return facts
		}
		length := int64(binary.LittleEndian.Uint32(head[4:]))
		part, err := file.part(at+8, min(length, 16))
		if err != nil {
			return facts
		}
		switch kind := string(head[:4]); {
		case kind == "VP8X" && len(part) >= 10:
			facts = sized(1+int(part[4])+int(part[5])<<8+int(part[6])<<16, 1+int(part[7])+int(part[8])<<8+int(part[9])<<16)
		case kind == "VP8 " && len(part) >= 10 && facts["width"] == nil:
			facts = sized(int(binary.LittleEndian.Uint16(part[6:])&0x3FFF), int(binary.LittleEndian.Uint16(part[8:])&0x3FFF))
		case kind == "VP8L" && len(part) >= 5 && facts["width"] == nil:
			bits := binary.LittleEndian.Uint32(part[1:])
			facts = sized(int(bits&0x3FFF)+1, int(bits>>14&0x3FFF)+1)
		case kind == "EXIF":
			if whole, err := file.part(at+8, length); err == nil {
				facts = exif([]byte(strings.TrimPrefix(string(whole), "Exif\x00\x00")), facts)
			}
		}
		at += 8 + length + length&1
	}
	return facts
}
