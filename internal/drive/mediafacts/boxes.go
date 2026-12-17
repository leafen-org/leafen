package mediafacts

import (
	"encoding/binary"
	"math"
)

// Files made of boxes, each a length, a name and what it holds: films
// (MP4, QuickTime) and the pictures phones take (HEIF).

type box struct {
	name     string
	from, to int64 // what it holds
}

// boxesMost is how many boxes are read in one place: more are no film's.
const boxesMost = 4096

// boxes are those in a stretch of a file.
func (file source) boxes(from, to int64) []box {
	var list []box
	for at := from; at+8 <= to && len(list) < boxesMost; {
		head, err := file.part(at, 8)
		if err != nil {
			break
		}
		length, start := int64(binary.BigEndian.Uint32(head)), at+8
		switch length {
		case 0:
			length = to - at
		case 1:
			more, err := file.part(at+8, 8)
			if err != nil {
				return list
			}
			wide := binary.BigEndian.Uint64(more)
			if wide > math.MaxInt64 {
				return list
			}
			length, start = int64(wide), at+16
		}
		if length < start-at || length > to-at {
			break
		}
		list = append(list, box{string(head[4:]), start, at + length})
		at += length
	}
	return list
}

func find(list []box, name string) (box, bool) {
	for _, one := range list {
		if one.name == name {
			return one, true
		}
	}
	return box{}, false
}

// movie reads a film's length and its picture's size, turned as it is shown.
func movie(file source) map[string]any {
	whole, has := find(file.boxes(0, file.size), "moov")
	if !has {
		return nil
	}
	facts := map[string]any{}
	parts := file.boxes(whole.from, whole.to)
	if head, has := find(parts, "mvhd"); has {
		if text, err := file.part(head.from, min(head.to-head.from, 32)); err == nil && len(text) >= 20 {
			scale, length := uint64(binary.BigEndian.Uint32(text[12:])), uint64(binary.BigEndian.Uint32(text[16:]))
			if text[0] == 1 && len(text) >= 32 {
				scale, length = uint64(binary.BigEndian.Uint32(text[20:])), binary.BigEndian.Uint64(text[24:])
			}
			if scale > 0 && length > 0 && length < 1<<52 {
				facts["durationMillis"] = int64(float64(length) / float64(scale) * 1000)
			}
		}
	}
	for _, track := range parts {
		if track.name != "trak" {
			continue
		}
		head, has := find(file.boxes(track.from, track.to), "tkhd")
		if !has {
			continue
		}
		text, err := file.part(head.from, min(head.to-head.from, 96))
		if err != nil || len(text) < 84 {
			continue
		}
		at := 76
		if text[0] == 1 {
			at = 88
		}
		if len(text) < at+8 {
			continue
		}
		width, height := int(binary.BigEndian.Uint32(text[at:])>>16), int(binary.BigEndian.Uint32(text[at+4:])>>16)
		if width == 0 || height == 0 {
			continue
		}
		// Its matrix turns it a quarter where what goes across comes from below.
		if across := int32(binary.BigEndian.Uint32(text[at-36:])); across == 0 {
			width, height = height, width
		}
		facts["width"], facts["height"] = width, height
		break
	}
	return facts
}

// heif reads the size of a phone's picture and its EXIF.
func heif(file source) map[string]any {
	facts := map[string]any{}
	meta, has := find(file.boxes(0, file.size), "meta")
	if !has || meta.to-meta.from < 4 {
		return facts
	}
	parts := file.boxes(meta.from+4, meta.to)
	if about, has := find(parts, "iprp"); has {
		if kept, has := find(file.boxes(about.from, about.to), "ipco"); has {
			most := 0
			for _, one := range file.boxes(kept.from, kept.to) {
				// The picture is the largest: the others are its tiles and its thumbnail.
				if text, err := file.part(one.from, min(one.to-one.from, 12)); one.name == "ispe" && err == nil && len(text) == 12 {
					width, height := int(binary.BigEndian.Uint32(text[4:])), int(binary.BigEndian.Uint32(text[8:]))
					if width > 0 && height > 0 && width < 1<<20 && height < 1<<20 && width*height > most {
						most = width * height
						facts["width"], facts["height"] = width, height
					}
				}
			}
		}
	}
	if at, length, has := file.item(parts, "Exif"); has {
		if text, err := file.part(at, length); err == nil && len(text) > 4 {
			if skip := int64(binary.BigEndian.Uint32(text)) + 4; skip < int64(len(text)) {
				facts = exif(text[skip:], facts)
			}
		}
	}
	return facts
}

// item is where the first item of a type is in a HEIF file.
func (file source) item(parts []box, kind string) (int64, int64, bool) {
	list, has := find(parts, "iinf")
	places, too := find(parts, "iloc")
	if !has || !too {
		return 0, 0, false
	}
	head, err := file.part(list.from, min(list.to-list.from, 8))
	if err != nil || len(head) < 6 {
		return 0, 0, false
	}
	start := list.from + 6
	if head[0] != 0 {
		start = list.from + 8
	}
	wanted, found := uint32(0), false
	for _, one := range file.boxes(start, list.to) {
		text, err := file.part(one.from, min(one.to-one.from, 14))
		if err != nil || one.name != "infe" || len(text) < 12 {
			continue
		}
		id, name := uint32(binary.BigEndian.Uint16(text[4:])), string(text[8:12])
		if text[0] == 3 && len(text) == 14 {
			id, name = binary.BigEndian.Uint32(text[4:]), string(text[10:14])
		}
		if text[0] >= 2 && name == kind {
			wanted, found = id, true
			break
		}
	}
	if !found {
		return 0, 0, false
	}
	text, err := file.part(places.from, places.to-places.from)
	if err != nil || len(text) < 8 {
		return 0, 0, false
	}
	read := &fields{text: text}
	version := read.number(1)
	read.number(3)
	widths := read.number(1)
	offsets, lengths := int(widths>>4), int(widths&15)
	widths = read.number(1)
	bases, indexes := int(widths>>4), int(widths&15)
	count, wide := read.number(2), 2
	if version == 2 {
		read.at -= 2
		count, wide = read.number(4), 4
	}
	for range min(count, 1<<16) {
		id, method := read.number(wide), uint64(0)
		if version == 1 || version == 2 {
			method = read.number(2) & 15
		}
		read.number(2)
		base := read.number(bases)
		extents := read.number(2)
		for index := range extents {
			if version == 1 || version == 2 {
				read.number(indexes)
			}
			at, length := read.number(offsets), read.number(lengths)
			if read.ended {
				return 0, 0, false
			}
			if uint32(id) == wanted && index == 0 {
				return int64(base + at), int64(length), method == 0 && base+at < math.MaxInt64 && length < partMost
			}
		}
		if read.ended {
			return 0, 0, false
		}
	}
	return 0, 0, false
}

// fields reads numbers one after another.
type fields struct {
	text  []byte
	at    int
	ended bool
}

func (read *fields) number(width int) uint64 {
	if read.at+width > len(read.text) {
		read.ended = true
		return 0
	}
	value := uint64(0)
	for _, part := range read.text[read.at : read.at+width] {
		value = value<<8 | uint64(part)
	}
	read.at += width
	return value
}

// matroska reads a WebM's or an MKV's length and its picture's size.
func matroska(file source) map[string]any {
	text, err := file.part(0, min(file.size, 1<<20))
	if err != nil {
		return nil
	}
	facts := map[string]any{}
	scale, length := 1_000_000.0, 0.0
	var walk func(text []byte, depth int)
	walk = func(text []byte, depth int) {
		for at := 0; at < len(text); {
			id, wide := element(text[at:], false)
			if wide == 0 {
				return
			}
			size, more := element(text[at+wide:], true)
			if more == 0 {
				return
			}
			from := at + wide + more
			to := len(text)
			if size < uint64(len(text)-from) {
				to = from + int(size)
			}
			body := text[from:to]
			switch id {
			case 0x18538067, 0x1549A966, 0x1654AE6B, 0xAE, 0xE0: // Segment, Info, Tracks, a track, its picture
				if depth < 8 {
					walk(body, depth+1)
				}
			case 0x1F43B675: // the film itself
				return
			case 0x2AD7B1:
				scale = float64(whole(body))
			case 0x4489:
				switch len(body) {
				case 4:
					length = float64(math.Float32frombits(binary.BigEndian.Uint32(body)))
				case 8:
					length = math.Float64frombits(binary.BigEndian.Uint64(body))
				}
			case 0xB0:
				if width := whole(body); width > 0 && width < 1<<20 {
					facts["width"] = int(width)
				}
			case 0xBA:
				if height := whole(body); height > 0 && height < 1<<20 {
					facts["height"] = int(height)
				}
			}
			at = to
		}
	}
	walk(text, 0)
	if millis := length * scale / 1e6; millis > 0 && millis < 1<<52 {
		facts["durationMillis"] = int64(millis)
	}
	return facts
}

func whole(text []byte) uint64 {
	value := uint64(0)
	for _, part := range text[:min(len(text), 8)] {
		value = value<<8 | uint64(part)
	}
	return value
}

// element reads one of Matroska's numbers of varying width, an ID with the
// mark of its width or a size without, and how many bytes it took.
func element(text []byte, size bool) (uint64, int) {
	if len(text) == 0 || text[0] == 0 {
		return 0, 0
	}
	width := 1
	for mark := byte(0x80); text[0]&mark == 0; mark >>= 1 {
		width++
	}
	if width > len(text) {
		return 0, 0
	}
	value := uint64(text[0])
	if size {
		value &= 1<<(8-width) - 1
	}
	for _, part := range text[1:width] {
		value = value<<8 | uint64(part)
	}
	if size && value == 1<<(7*width)-1 {
		// Unknown: to the end.
		value = math.MaxUint64
	}
	return value, width
}
