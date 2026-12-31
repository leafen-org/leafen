package filetraces

import (
	"bytes"
	"encoding/binary"
)

// A film or a sound in the ISO media file form — MP4, a QuickTime film, an
// M4A sound — and an AVIF picture, which is written in it too, are copied as
// they play and show. What a camera or a program wrote of them is blanked
// where it is: a box of it is made a "free" box of the same size, filled
// with nothing, so that every offset into the file stays true. That is the
// films' and the tracks' user data and metadata (where and when it was made,
// by whom, with what, its title), boxes of a program's own (uuid, XMP), when
// a film and a track were made and changed, the samples of a track that
// times metadata (a camera's place and motion), and an AVIF picture's Exif
// and XMP. Which way up a picture stands and its colour profile are boxes of
// how it is drawn, and stay.

// box is one box of an ISO media file: where it begins, where its content
// begins and where it ends.
type box struct {
	kind              string
	at, inside, after int
}

// filmDepthMost is the deepest a film's boxes are walked below its top box:
// the deepest a film nests the boxes walked is four (moov, trak, mdia,
// minf, stbl). A film that nests them deeper isn't one written as this
// reads, whatever its boxes say.
const filmDepthMost = 8

// eachBox walks the boxes from `from` to `to`, each read where it is and none
// kept, until visit says to stop; false where visit stopped, or where a box
// runs past its end, which the file doesn't end with: what follows is no box.
func eachBox(data []byte, from, to int, visit func(box) bool) bool {
	for at := from; at < to; {
		if to-at < 8 {
			return false
		}
		size := int(binary.BigEndian.Uint32(data[at:]))
		inside := at + 8
		switch size {
		case 0:
			size = to - at
		case 1:
			if to-at < 16 {
				return false
			}
			large := binary.BigEndian.Uint64(data[at+8:])
			if large > uint64(to-at) {
				return false
			}
			size, inside = int(large), at+16
		}
		if size < inside-at || size > to-at {
			return false
		}
		if !visit(box{kind: string(data[at+4 : at+8]), at: at, inside: inside, after: at + size}) {
			return false
		}
		at += size
	}
	return true
}

// blank makes a box a free one with nothing in it, its size as it was.
func blank(data []byte, of box) {
	copy(data[of.at+4:], "free")
	clear(data[of.inside:of.after])
}

// isoContainers are the boxes made of boxes that are walked, and isoMetadata
// those blanked wherever they are below the top.
var (
	isoContainers = map[string]bool{"moov": true, "trak": true, "mdia": true, "minf": true, "stbl": true, "edts": true, "dinf": true, "mvex": true,
		"moof": true, "traf": true, "mfra": true}
	isoMetadata = map[string]bool{"udta": true, "meta": true, "uuid": true, "XMP_": true, "Xtra": true, "ilst": true, "keys": true, "loci": true}
	// isoTop are the boxes the top of the file keeps: any other is blanked.
	isoTop = map[string]bool{"ftyp": true, "styp": true, "moov": true, "mdat": true, "moof": true, "mfra": true, "sidx": true, "ssix": true, "free": true,
		"skip": true, "wide": true, "pdin": true, "prft": true, "emsg": true, "pnot": true}
	// heifBrands mark a file whose top-level meta holds its pictures (AVIF, HEIF).
	heifBrands = []string{"avif", "avis", "mif1", "msf1", "heic", "heix", "hevc", "hevx"}
)

// cleanISO blanks, in data, what of an ISO media file stays behind; false
// where it isn't one written as this reads, and then what it blanked is no
// copy's.
func cleanISO(data []byte) bool {
	first, pictures := true, false
	return eachBox(data, 0, len(data), func(each box) bool {
		if first {
			first = false
			if !isoTop[each.kind] && each.kind != "meta" {
				return false
			}
			pictures = each.kind == "ftyp" && hasBrand(data[each.inside:each.after], heifBrands)
		}
		switch {
		case each.kind == "meta" && pictures:
			return cleanItems(data, each)
		case each.kind == "moov" || each.kind == "moof":
			return cleanFilm(data, each, 0)
		case !isoTop[each.kind]:
			blank(data, each)
		}
		return true
	}) && !first
}

// hasBrand says whether a file type box names one of the brands.
func hasBrand(ftyp []byte, brands []string) bool {
	for at := 0; at+4 <= len(ftyp); at += 4 {
		if at == 4 {
			continue // the minor version
		}
		for _, brand := range brands {
			if string(ftyp[at:at+4]) == brand {
				return true
			}
		}
	}
	return false
}

// cleanFilm blanks a film's metadata, its tracks' times and the samples of
// the tracks that time metadata, depth boxes below its top one.
func cleanFilm(data []byte, film box, depth int) bool {
	if depth > filmDepthMost {
		return false
	}
	return eachBox(data, film.inside, film.after, func(each box) bool {
		switch {
		case isoMetadata[each.kind]:
			blank(data, each)
		case each.kind == "mvhd" || each.kind == "tkhd" || each.kind == "mdhd":
			forgetTimes(data, each)
		case each.kind == "trak" && timesMetadata(data, each):
			if !blankSamples(data, each) {
				return false
			}
			blank(data, each)
		case isoContainers[each.kind]:
			return cleanFilm(data, each, depth+1)
		}
		return true
	})
}

// forgetTimes clears when a film, a track or its media was made and changed.
func forgetTimes(data []byte, header box) {
	content := data[header.inside:header.after]
	if len(content) < 4 {
		return
	}
	width := 4
	if content[0] == 1 {
		width = 8
	}
	if len(content) >= 4+2*width {
		clear(content[4 : 4+2*width])
	}
}

// timesMetadata says whether a track's media is timed metadata, by its
// handler: a camera's place and motion as it filmed, which nothing plays.
func timesMetadata(data []byte, track box) bool {
	handler := findBox(data, track, "mdia", "hdlr")
	if handler == nil || handler.after-handler.inside < 12 {
		return false
	}
	kind := string(data[handler.inside+8 : handler.inside+12])
	return kind == "meta" || kind == "camm" || kind == "gpmd"
}

// findBox is the first box at a path below one; nil where there is none.
func findBox(data []byte, from box, path ...string) *box {
	for _, step := range path {
		found := false
		eachBox(data, from.inside, from.after, func(each box) bool {
			if each.kind == step {
				from, found = each, true
			}
			return !found
		})
		if !found {
			return nil
		}
	}
	return &from
}

// blankSamples clears a track's samples where its sample table says they
// are; false where it says they are outside the file, or that they overlap
// past the file's own length: a track's samples are each somewhere else.
func blankSamples(data []byte, track box) bool {
	table := findBox(data, track, "mdia", "minf", "stbl")
	if table == nil {
		return true
	}
	sizes, chunks, runs := findBox(data, *table, "stsz"), findBox(data, *table, "stco"), findBox(data, *table, "stsc")
	width := 4
	if chunks == nil {
		chunks, width = findBox(data, *table, "co64"), 8
	}
	if sizes == nil || chunks == nil || runs == nil {
		return true
	}
	offsets := entriesOf(data[chunks.inside:chunks.after], 8, width)
	lengths := sampleSizes(data[sizes.inside:sizes.after])
	held := samplesHeld{entries: entriesOf(data[runs.inside:runs.after], 8, 12)}
	sample, cleared := 0, 0
	for chunk := range offsets.count {
		at := offsets.value(chunk)
		for count := held.in(chunk + 1); count > 0 && sample < lengths.count; count, sample = count-1, sample+1 {
			length := lengths.value(sample)
			if cleared += length; at < 0 || at > len(data) || length < 0 || length > len(data)-at || cleared > len(data) {
				return false
			}
			clear(data[at : at+length])
			at += length
		}
	}
	return true
}

// entries are a table box's entries, read where they are: count of them,
// each width bytes wide, from head on; no more than its content holds,
// whatever it says.
type entries struct {
	content            []byte
	count, head, width int
}

func entriesOf(content []byte, head, width int) entries {
	if len(content) < head {
		return entries{}
	}
	said := int(binary.BigEndian.Uint32(content[head-4:]))
	return entries{content: content, count: max(0, min(said, (len(content)-head)/width)), head: head, width: width}
}

// value is the first number of an entry, as wide as the entry where it is
// one number alone.
func (table entries) value(index int) int {
	at := table.head + index*table.width
	if table.width == 8 {
		return int(binary.BigEndian.Uint64(table.content[at:]))
	}
	return int(binary.BigEndian.Uint32(table.content[at:]))
}

// sizes are a sample size box's: each sample's, or one size for all.
type sizes struct {
	entries
	same int
}

func sampleSizes(content []byte) sizes {
	if len(content) < 12 {
		return sizes{}
	}
	same := int(binary.BigEndian.Uint32(content[4:]))
	if same == 0 {
		return sizes{entries: entriesOf(content, 12, 4)}
	}
	return sizes{entries: entries{count: min(int(binary.BigEndian.Uint32(content[8:])), len(content))}, same: same}
}

func (table sizes) value(index int) int {
	if table.same != 0 {
		return table.same
	}
	return table.entries.value(index)
}

// samplesHeld reads how many samples each chunk holds by the runs of chunks
// that hold the same number (stsc), chunks counted from 1 and asked for in
// their order: each run is read once, however many chunks there are.
type samplesHeld struct {
	entries
	next, held int
}

func (runs *samplesHeld) in(chunk int) int {
	for ; runs.next < runs.count; runs.next++ {
		at := runs.head + runs.next*runs.width
		if int(binary.BigEndian.Uint32(runs.content[at:])) > chunk {
			break
		}
		runs.held = int(binary.BigEndian.Uint32(runs.content[at+4:]))
	}
	return runs.held
}

// cleanItems blanks a picture file's Exif and XMP, items of its top-level
// meta box written where its item locations say; false where they say
// those are outside the file, or more of it than there is.
func cleanItems(data []byte, meta box) bool {
	if meta.after-meta.inside < 4 {
		return false
	}
	var infos, locations, held *box
	if !eachBox(data, meta.inside+4, meta.after, func(each box) bool {
		switch each.kind {
		case "iinf":
			infos = &each
		case "iloc":
			locations = &each
		case "idat":
			held = &each
		case "udta", "uuid", "XMP_":
			blank(data, each)
		}
		return true
	}) {
		return false
	}
	if infos == nil || locations == nil {
		return true
	}
	told, cleared := toldItems(data, *infos), 0
	for _, extent := range itemExtents(data[locations.inside:locations.after]) {
		if !told[extent.item] {
			continue
		}
		from := extent.offset
		if extent.inIdat {
			if held == nil {
				continue
			}
			from += held.inside
		}
		if cleared += extent.length; from < 0 || from > len(data) || extent.length < 0 || extent.length > len(data)-from || cleared > len(data) {
			return false
		}
		clear(data[from : from+extent.length])
	}
	return true
}

// toldItems are the items of an item information box that tell of the
// picture rather than draw it: its Exif, and XMP written as a MIME item.
func toldItems(data []byte, infos box) map[uint32]bool {
	told := map[uint32]bool{}
	content := data[infos.inside:infos.after]
	if len(content) < 6 {
		return told
	}
	start := 6
	if content[0] != 0 {
		start = 8
	}
	eachBox(data, infos.inside+start, infos.after, func(entry box) bool {
		body := data[entry.inside:entry.after]
		if entry.kind != "infe" || len(body) < 4 || body[0] < 2 {
			return true
		}
		at, item := 4, uint32(0)
		if body[0] == 2 && len(body) >= 12 {
			item, at = uint32(binary.BigEndian.Uint16(body[4:])), 8
		} else if body[0] >= 3 && len(body) >= 14 {
			item, at = binary.BigEndian.Uint32(body[4:]), 10
		} else {
			return true
		}
		kind := string(body[at : at+4])
		if kind == "Exif" || kind == "mime" && bytes.Contains(body[at+4:], []byte("rdf+xml")) {
			told[item] = true
		}
		return true
	})
	return told
}

type extent struct {
	item           uint32
	offset, length int
	inIdat         bool
}

// itemExtents reads an item location box: where each item's bytes are.
func itemExtents(content []byte) []extent {
	if len(content) < 8 {
		return nil
	}
	version := content[0]
	offsetSize, lengthSize, baseSize, indexSize := int(content[4]>>4), int(content[4]&15), int(content[5]>>4), 0
	if version == 1 || version == 2 {
		indexSize = int(content[5] & 15)
	}
	read := func(at, size int) (int, bool) {
		if at+size > len(content) {
			return 0, false
		}
		value := 0
		for _, one := range content[at : at+size] {
			value = value<<8 | int(one)
		}
		return value, true
	}
	// An item whose extents take no room would be read without end.
	if offsetSize+lengthSize+indexSize == 0 {
		return nil
	}
	at, count, ok := 6, 0, true
	if version < 2 {
		count, ok = read(at, 2)
		at += 2
	} else {
		count, ok = read(at, 4)
		at += 4
	}
	found := []extent{}
	for ; ok && count > 0; count-- {
		idSize := 2
		if version == 2 {
			idSize = 4
		}
		id, _ := read(at, idSize)
		at += idSize
		method := 0
		if version == 1 || version == 2 {
			method, _ = read(at, 2)
			method &= 15
			at += 2
		}
		at += 2 // the data reference
		base, _ := read(at, baseSize)
		at += baseSize
		extents, more := read(at, 2)
		at += 2
		if !more {
			return found
		}
		for ; extents > 0; extents-- {
			at += indexSize
			offset, okOffset := read(at, offsetSize)
			length, okLength := read(at+offsetSize, lengthSize)
			at += offsetSize + lengthSize
			if !okOffset || !okLength {
				return found
			}
			if method <= 1 {
				found = append(found, extent{item: uint32(id), offset: base + offset, length: length, inIdat: method == 1})
			}
		}
	}
	return found
}
