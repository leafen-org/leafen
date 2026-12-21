package webcopy

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
)

// A film or a sound a presentation plays is copied as it plays, without
// what a camera or a program wrote of it, as a picture is (photo.go): an MP4
// or QuickTime film and an M4A sound (isobmff.go), an MP3 without its ID3
// and APE tags, a WAV without its chunks of words (LIST, bext, iXML, id3,
// XMP), a FLAC whose comments and pictures are made padding, and a WebM or
// Matroska film whose tags, attachments, title and the program and day it
// was made with are made void. A kind a browser doesn't play, or one that
// can't be read, is written empty: the page plays none of those either.

// copyMedia writes a film or a sound as it plays; one of a kind this
// doesn't copy, as an empty part.
func (file *office) copyMedia(name string, content io.Reader) error {
	cleaned, err := cleanMedia(content)
	if err != nil {
		return err
	}
	entry := file.parts[name]
	return file.writeWhole(name, file.typeOf(name), cleaned, entry != nil && entry.Method == zip.Store)
}

// cleanMedia answers the bytes of a film or a sound to copy, the empty ones
// where its kind isn't one this copies.
func cleanMedia(read io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(read, heldMost+1))
	if err != nil {
		return nil, err
	}
	if len(data) > heldMost {
		return nil, ErrTooLarge
	}
	starts := func(with string) bool { return bytes.HasPrefix(data, []byte(with)) }
	switch {
	case len(data) >= 12 && starts("RIFF") && string(data[8:12]) == "WAVE":
		return cleanWAV(data), nil
	case starts("ID3") || len(data) >= 2 && data[0] == 0xff && data[1]&0xe0 == 0xe0:
		return cleanMP3(data), nil
	case starts("fLaC"):
		if cleanFLAC(data) {
			return data, nil
		}
	case starts("\x1a\x45\xdf\xa3"):
		if cleanEBML(data, 0, len(data), 0) {
			return data, nil
		}
	case len(data) >= 8:
		if cleanISO(data) {
			return data, nil
		}
	}
	return nil, nil
}

// cleanMP3 is an MP3's frames without the tags before and after them.
func cleanMP3(data []byte) []byte {
	if len(data) >= 10 && bytes.HasPrefix(data, []byte("ID3")) {
		size := int(data[6]&0x7f)<<21 | int(data[7]&0x7f)<<14 | int(data[8]&0x7f)<<7 | int(data[9]&0x7f)
		size += 10
		if data[5]&0x10 != 0 {
			size += 10 // its footer
		}
		if size > len(data) {
			return nil
		}
		data = data[size:]
	}
	for changed := true; changed; {
		changed = false
		if len(data) >= 128 && bytes.Equal(data[len(data)-128:len(data)-125], []byte("TAG")) {
			data, changed = data[:len(data)-128], true
		}
		if len(data) >= 32 && bytes.Equal(data[len(data)-32:len(data)-24], []byte("APETAGEX")) {
			size := int(binary.LittleEndian.Uint32(data[len(data)-20:]))
			if data[len(data)-9]&0x80 != 0 {
				size += 32 // its header too
			}
			if size > len(data) {
				return nil
			}
			data, changed = data[:len(data)-size], true
		}
	}
	return data
}

// wavKept are the chunks of a WAV that play it.
var wavKept = map[string]bool{"fmt ": true, "data": true, "fact": true}

// cleanWAV is a WAV of the chunks that play it.
func cleanWAV(data []byte) []byte {
	kept := []byte("RIFF\x00\x00\x00\x00WAVE")
	for at := 12; at+8 <= len(data); {
		size := int(binary.LittleEndian.Uint32(data[at+4:]))
		end := at + 8 + size + size&1
		if at+8+size > len(data) {
			return nil
		}
		if wavKept[string(data[at:at+4])] {
			kept = append(kept, data[at:at+8+size]...)
			if size&1 == 1 {
				kept = append(kept, 0)
			}
		}
		at = end
	}
	binary.LittleEndian.PutUint32(kept[4:], uint32(len(kept)-8))
	return kept
}

// cleanFLAC makes a FLAC's comments, pictures and what programs added
// padding of the same size; false where its blocks can't be read.
func cleanFLAC(data []byte) bool {
	for at := 4; at+4 <= len(data); {
		last, kind := data[at]&0x80 != 0, data[at]&0x7f
		size := int(data[at+1])<<16 | int(data[at+2])<<8 | int(data[at+3])
		if at+4+size > len(data) {
			return false
		}
		if kind != 0 && kind != 1 && kind != 3 {
			data[at] = data[at]&0x80 | 1
			clear(data[at+4 : at+4+size])
		}
		if last {
			return true
		}
		at += 4 + size
	}
	return false
}

// ebmlVoided are the elements of a WebM or Matroska film made void: its
// tags, attachments, title, the day it was made and the programs that wrote it.
var ebmlVoided = map[uint32]bool{0x1254c367: true, 0x1941a469: true, 0x7ba9: true, 0x4461: true, 0x4d80: true, 0x5741: true}

// ebmlWalked are those whose elements are read: the segment and its information.
var ebmlWalked = map[uint32]bool{0x18538067: true, 0x1549a966: true}

// cleanEBML voids, in place, the elements of a film that tell of it rather
// than play it; false where they can't be read.
func cleanEBML(data []byte, from, to, depth int) bool {
	for at := from; at < to; {
		id, idSize := ebmlID(data[at:to])
		size, sizeSize := ebmlSize(data[at+idSize : to])
		if idSize == 0 || sizeSize == 0 {
			return false
		}
		inside := at + idSize + sizeSize
		end := inside + size
		if size < 0 {
			end = to // of a size not said: to its parent's end
		}
		if end > to {
			return false
		}
		switch {
		case ebmlVoided[id]:
			voidElement(data, at, end)
		case ebmlWalked[id] && depth < 2:
			if !cleanEBML(data, inside, end, depth+1) {
				return false
			}
		}
		at = end
	}
	return true
}

// ebmlID reads an element's ID, its marker bits kept, and its length.
func ebmlID(data []byte) (uint32, int) {
	if len(data) == 0 || data[0] == 0 {
		return 0, 0
	}
	length := 1
	for mark := byte(0x80); data[0]&mark == 0; mark >>= 1 {
		length++
	}
	if length > 4 || length > len(data) {
		return 0, 0
	}
	id := uint32(0)
	for _, one := range data[:length] {
		id = id<<8 | uint32(one)
	}
	return id, length
}

// ebmlSize reads an element's size and its length; -1 for a size not said.
func ebmlSize(data []byte) (int, int) {
	if len(data) == 0 || data[0] == 0 {
		return 0, 0
	}
	length := 1
	for mark := byte(0x80); data[0]&mark == 0; mark >>= 1 {
		length++
	}
	if length > 8 || length > len(data) {
		return 0, 0
	}
	value := uint64(data[0] & (0xff >> length))
	unknown := value == uint64(0xff>>length)
	for _, one := range data[1:length] {
		value = value<<8 | uint64(one)
		unknown = unknown && one == 0xff
	}
	if unknown {
		return -1, length
	}
	if value > uint64(len(data)) {
		return int(min(value, 1<<40)), length
	}
	return int(value), length
}

// voidElement writes a void element over one, its length as it was.
func voidElement(data []byte, at, end int) {
	total := end - at
	if total < 2 {
		return
	}
	sizeLength := min(8, total-1)
	inside := total - 1 - sizeLength
	data[at] = 0xec
	size := uint64(inside)
	for n := sizeLength - 1; n >= 0; n-- {
		data[at+1+n] = byte(size)
		size >>= 8
	}
	data[at+1] |= byte(0x80 >> (sizeLength - 1))
	clear(data[at+1+sizeLength : end])
}
