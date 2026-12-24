package mediafacts

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// An MP4's or a QuickTime film's caption tracks (3GPP timed text, WebVTT) and
// its chapters: the text track its other tracks name as theirs, or the list
// some programs write beside them.

// textTrack is a track of words, as its boxes describe it.
type textTrack struct {
	Track
	id           uint32
	scale, delay int64 // units a second, and how long after the film's start it begins, in milliseconds
	format       string
	table        box
}

func movieWithin(file source) Within {
	whole, has := find(file.boxes(0, file.size), "moov")
	if !has {
		return Within{}
	}
	parts := file.boxes(whole.from, whole.to)
	filmScale := int64(0)
	if head, has := find(parts, "mvhd"); has {
		filmScale, _ = file.scaleOf(head)
	}
	chapters := map[uint32]bool{}
	var texts []textTrack
	for _, part := range parts {
		if part.name != "trak" {
			continue
		}
		inside := file.boxes(part.from, part.to)
		if names, has := find(inside, "tref"); has {
			if list, has := find(file.boxes(names.from, names.to), "chap"); has {
				if text, err := file.part(list.from, min(list.to-list.from, 256)); err == nil {
					for at := 0; at+4 <= len(text); at += 4 {
						chapters[binary.BigEndian.Uint32(text[at:])] = true
					}
				}
			}
		}
		if text, is := file.textTrack(inside, filmScale); is && len(texts) < tracksMost {
			texts = append(texts, text)
		}
	}
	var found Within
	for _, text := range texts {
		if chapters[text.id] {
			if found.Chapters == nil {
				file.samples(text, func(from, _ int64, sample []byte) bool {
					if title := titled(timedText(sample)); title != "" {
						found.Chapters = append(found.Chapters, Chapter{At: max(from, 0), Title: title})
					}
					return len(found.Chapters) < chaptersMost
				})
			}
			continue
		}
		file.samples(text, func(from, to int64, sample []byte) bool {
			if text.format == "wvtt" {
				text.add(from, to, vttSample(sample))
			} else {
				text.add(from, to, plain(timedText(sample)))
			}
			return !text.full()
		})
		found.Tracks = append(found.Tracks, text.Track)
	}
	if found.Chapters == nil {
		if beside, has := find(parts, "udta"); has {
			if list, has := find(file.boxes(beside.from, beside.to), "chpl"); has {
				found.Chapters = file.chapterList(list)
			}
		}
	}
	return found
}

// scaleOf reads how many units a second a header counts in, and where in it
// what follows its times begins.
func (file source) scaleOf(head box) (int64, []byte) {
	text, err := file.part(head.from, min(head.to-head.from, 64))
	if err != nil || len(text) < 24 {
		return 0, nil
	}
	if text[0] == 1 {
		if len(text) < 36 {
			return 0, nil
		}
		return int64(binary.BigEndian.Uint32(text[20:])), text[32:]
	}
	return int64(binary.BigEndian.Uint32(text[12:])), text[20:]
}

// textTrack reads what a track of words says of itself; false for another's.
func (file source) textTrack(inside []box, filmScale int64) (textTrack, bool) {
	var track textTrack
	media, has := find(inside, "mdia")
	if !has {
		return track, false
	}
	parts := file.boxes(media.from, media.to)
	kind, _ := find(parts, "hdlr")
	if text, err := file.part(kind.from, min(kind.to-kind.from, 12)); err != nil || len(text) < 12 ||
		!strings.Contains("text sbtl subt", string(text[8:12])) {
		return track, false
	}
	if head, has := find(parts, "mdhd"); has {
		var after []byte
		if track.scale, after = file.scaleOf(head); len(after) >= 2 {
			track.Language = packedLanguage(binary.BigEndian.Uint16(after))
		}
	}
	if own, has := find(parts, "elng"); has {
		if text, err := file.part(own.from, min(own.to-own.from, 64)); err == nil && len(text) > 4 {
			track.Language = titled(string(text[4:]))
		}
	}
	if head, has := find(inside, "tkhd"); has {
		text, err := file.part(head.from, min(head.to-head.from, 24))
		if err != nil || len(text) < 24 {
			return track, false
		}
		if track.id = binary.BigEndian.Uint32(text[12:]); text[0] == 1 {
			track.id = binary.BigEndian.Uint32(text[20:])
		}
	}
	if beside, has := find(inside, "udta"); has {
		if name, has := find(file.boxes(beside.from, beside.to), "name"); has {
			if text, err := file.part(name.from, min(name.to-name.from, 400)); err == nil {
				track.Name = titled(string(text))
			}
		}
	}
	about, has := find(parts, "minf")
	if !has || track.scale <= 0 {
		return track, false
	}
	if track.table, has = find(file.boxes(about.from, about.to), "stbl"); !has {
		return track, false
	}
	if kinds, has := find(file.boxes(track.table.from, track.table.to), "stsd"); has {
		if text, err := file.part(kinds.from, min(kinds.to-kinds.from, 16)); err == nil && len(text) == 16 {
			track.format = string(text[12:])
		}
	}
	track.delay = file.delayOf(inside, filmScale, track.scale)
	return track, track.format == "tx3g" || track.format == "text" || track.format == "wvtt"
}

// packedLanguage is a header's language, three letters of five bits each; ""
// for one it leaves unsaid.
func packedLanguage(packed uint16) string {
	letters := []byte{byte(packed>>10&31) + 0x60, byte(packed>>5&31) + 0x60, byte(packed&31) + 0x60}
	for _, letter := range letters {
		if letter < 'a' || letter > 'z' {
			return ""
		}
	}
	if said := string(letters); said != "und" {
		return said
	}
	return ""
}

// delayOf reads how much later than the film a track begins, from the edits
// before its first sample.
func (file source) delayOf(inside []box, filmScale, scale int64) int64 {
	edits, has := find(inside, "edts")
	if !has || filmScale <= 0 {
		return 0
	}
	list, has := find(file.boxes(edits.from, edits.to), "elst")
	if !has {
		return 0
	}
	text, err := file.part(list.from, min(list.to-list.from, 512))
	if err != nil {
		return 0
	}
	read := &fields{text: text}
	wide := 4
	if read.number(1) == 1 {
		wide = 8
	}
	read.number(3)
	delay := int64(0)
	for range min(read.number(4), 16) {
		length, start := int64(read.number(wide)), int64(read.number(wide))
		read.number(4)
		if read.ended || length < 0 || length > 1<<40 {
			break
		}
		if wide == 4 {
			start = int64(int32(start))
		}
		if start >= 0 {
			if start > 1<<40 {
				return 0
			}
			return delay - start*1000/scale
		}
		delay += length * 1000 / filmScale
	}
	return delay
}

// samples reads a track's samples in their order, each with when it is shown
// in the film, in milliseconds, for as long as each wants more.
func (file source) samples(track textTrack, each func(from, to int64, sample []byte) bool) {
	parts := file.boxes(track.table.from, track.table.to)
	table := func(name string) *fields {
		one, _ := find(parts, name)
		text, err := file.part(one.from, min(one.to-one.from, tableMost))
		if err != nil {
			return &fields{ended: true}
		}
		return &fields{text: text}
	}
	sizes, times, places, wide := table("stsz"), table("stts"), table("stco"), 4
	if places.ended || len(places.text) == 0 {
		places, wide = table("co64"), 8
	}
	groups := table("stsc")
	for _, one := range []*fields{times, places, groups} {
		one.number(4)
	}
	sizes.number(4)
	same := int64(sizes.number(4))
	count := min(sizes.number(4), cuesMost)
	times.number(4)
	chunks := places.number(4)
	groups.number(4)
	// The samples stand in chunks, so many in each from one chunk's number to the next's.
	nextFrom, inEach := groups.number(4), uint64(0)
	left, length, at := uint64(0), int64(0), int64(0)
	for sample, chunk := uint64(0), uint64(1); sample < count && chunk <= chunks; chunk++ {
		for !groups.ended && nextFrom == chunk {
			inEach = groups.number(4)
			groups.number(4)
			nextFrom = groups.number(4)
		}
		place := int64(places.number(wide))
		if places.ended || inEach == 0 {
			return
		}
		for range min(inEach, count-sample) {
			size := same
			if same == 0 {
				size = int64(sizes.number(4))
			}
			for left == 0 && !times.ended {
				left, length = times.number(4), int64(times.number(4))
			}
			if left == 0 || sizes.ended && same == 0 {
				return
			}
			if size > 2 && size <= wordsMost {
				text, err := file.part(place, size)
				if err != nil || !each(at*1000/track.scale+track.delay, (at+length)*1000/track.scale+track.delay, text) {
					return
				}
			}
			at, left, place, sample = at+length, left-1, place+size, sample+1
		}
	}
}

// timedText is a 3GPP or QuickTime sample's words: their length, then them.
func timedText(sample []byte) string {
	if len(sample) < 2 {
		return ""
	}
	length := int(binary.BigEndian.Uint16(sample))
	text := sample[2:min(len(sample), 2+length)]
	if len(text) < 2 || text[0] != 0xFE || text[1] != 0xFF {
		return string(text)
	}
	units := make([]uint16, 0, len(text)/2)
	for at := 2; at+2 <= len(text); at += 2 {
		units = append(units, binary.BigEndian.Uint16(text[at:]))
	}
	return string(utf16.Decode(units))
}

// vttSample is a WebVTT sample's words: those of each cue shown then.
func vttSample(sample []byte) string {
	inside := source{from: strings.NewReader(string(sample)), size: int64(len(sample))}
	var said []string
	for _, cue := range inside.boxes(0, inside.size) {
		if cue.name != "vttc" {
			continue
		}
		if words, has := find(inside.boxes(cue.from, cue.to), "payl"); has {
			said = append(said, string(sample[words.from:words.to]))
		}
	}
	return strings.Join(said, "\n")
}

// chapterList reads the list of chapters some programs write beside a film's
// tracks: each its start, in tenths of a millionth of a second, and its title.
func (file source) chapterList(list box) []Chapter {
	text, err := file.part(list.from, min(list.to-list.from, 1<<20))
	if err != nil {
		return nil
	}
	read := &fields{text: text}
	if read.number(4)>>24 != 0 {
		read.number(4)
	}
	var found []Chapter
	for range read.number(1) {
		at, length := read.number(8), int(read.number(1))
		if read.ended || read.at+length > len(text) || at > 1<<56 {
			break
		}
		if title := titled(string(text[read.at : read.at+length])); title != "" {
			found = append(found, Chapter{At: int64(at / 10_000), Title: title})
		}
		read.at += length
	}
	return found
}
