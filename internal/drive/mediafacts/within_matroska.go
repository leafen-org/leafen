package mediafacts

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
)

// A WebM's or an MKV's caption tracks (SubRip, WebVTT, SubStation) and its
// chapters. Its captions stand among the film's pictures and sound: only those
// its index leads to are read, not the whole film.

// piece is one of Matroska's elements in the file.
type piece struct {
	id       uint64
	from, to int64 // what it holds
}

// Matroska's elements, by the names its specification gives them.
const (
	mkvSegment, mkvSeekHead, mkvSeek, mkvSeekID, mkvSeekPosition = 0x18538067, 0x114D9B74, 0x4DBB, 0x53AB, 0x53AC
	mkvInfo, mkvTimestampScale, mkvCluster, mkvTimestamp         = 0x1549A966, 0x2AD7B1, 0x1F43B675, 0xE7
	mkvTracks, mkvTrackEntry, mkvTrackNumber, mkvTrackType       = 0x1654AE6B, 0xAE, 0xD7, 0x83
	mkvCodecID, mkvLanguage, mkvLanguageBCP47, mkvName           = 0x86, 0x22B59C, 0x22B59D, 0x536E
	mkvEncodings, mkvEncoding, mkvCompression, mkvCompAlgo       = 0x6D80, 0x6240, 0x5034, 0x4254
	mkvCompSettings, mkvEncryption                               = 0x4255, 0x5035
	mkvCues, mkvCuePoint, mkvCueTime, mkvCueTrackPositions       = 0x1C53BB6B, 0xBB, 0xB3, 0xB7
	mkvCueTrack, mkvCueCluster, mkvCueRelative, mkvCueDuration   = 0xF7, 0xF1, 0xF0, 0xB2
	mkvBlockGroup, mkvBlock, mkvSimpleBlock, mkvBlockDuration    = 0xA0, 0xA1, 0xA3, 0x9B
	mkvChapters, mkvEdition, mkvChapterAtom, mkvChapterStart     = 0x1043A770, 0x45B9, 0xB6, 0x91
	mkvChapterHidden, mkvChapterDisplay, mkvChapterString        = 0x98, 0x80, 0x85
)

// pieceAt reads the element at a place; false for none.
func (file source) pieceAt(at, end int64) (piece, bool) {
	head, err := file.part(at, min(end-at, 12))
	if err != nil {
		return piece{}, false
	}
	id, wide := element(head, false)
	if wide == 0 {
		return piece{}, false
	}
	size, more := element(head[wide:], true)
	if more == 0 {
		return piece{}, false
	}
	one := piece{id: id, from: at + int64(wide+more), to: end}
	if size < uint64(end-one.from) {
		one.to = one.from + int64(size)
	}
	return one, true
}

// pieces are the elements in a stretch of the file, up to one of a kind.
func (file source) pieces(from, to int64, until uint64) []piece {
	var list []piece
	for at := from; at < to && len(list) < boxesMost; {
		one, is := file.pieceAt(at, to)
		if !is || one.id == until {
			break
		}
		list = append(list, one)
		at = one.to
	}
	return list
}

// mkvText is a caption track as its entry describes it.
type mkvText struct {
	Track
	number   uint64
	codec    string
	head     []byte // what is left out of the start of each caption
	deflated bool
}

func matroskaWithin(file source) Within {
	var found Within
	var film piece
	for _, one := range file.pieces(0, file.size, 0) {
		if film = one; one.id == mkvSegment {
			break
		}
	}
	if film.id != mkvSegment {
		return found
	}
	// Its parts before the film itself, and those its index says are elsewhere.
	parts := map[uint64]piece{}
	for _, one := range file.pieces(film.from, film.to, mkvCluster) {
		if one.id != mkvSeekHead {
			parts[one.id] = one
			continue
		}
		for _, seek := range file.pieces(one.from, one.to, 0) {
			var id, place uint64
			for _, said := range file.pieces(seek.from, seek.to, 0) {
				switch text, _ := file.part(said.from, min(said.to-said.from, 8)); said.id {
				case mkvSeekID:
					id = whole(text)
				case mkvSeekPosition:
					place = whole(text)
				}
			}
			if _, has := parts[id]; has || id == 0 || place >= uint64(film.to-film.from) {
				continue
			}
			if other, is := file.pieceAt(film.from+int64(place), film.to); is && other.id == id {
				parts[id] = other
			}
		}
	}
	scale := uint64(1_000_000)
	for _, one := range file.pieces(parts[mkvInfo].from, parts[mkvInfo].to, 0) {
		if text, err := file.part(one.from, min(one.to-one.from, 8)); one.id == mkvTimestampScale && err == nil && whole(text) > 0 {
			scale = whole(text)
		}
	}
	found.Chapters = file.mkvChapters(parts[mkvChapters])
	texts := file.mkvTexts(parts[mkvTracks])
	if len(texts) > 0 {
		file.mkvCaptions(film, parts[mkvCues], texts, scale)
	}
	for _, text := range texts {
		slices.SortStableFunc(text.Cues, func(a, b Cue) int { return int(min(max(a.From-b.From, -1), 1)) })
		found.Tracks = append(found.Tracks, text.Track)
	}
	return found
}

// mkvTexts reads the entries of the film's caption tracks.
func (file source) mkvTexts(tracks piece) []*mkvText {
	var texts []*mkvText
	for _, entry := range file.pieces(tracks.from, tracks.to, 0) {
		if entry.id != mkvTrackEntry || len(texts) >= tracksMost {
			continue
		}
		text, kind, sealed := &mkvText{}, uint64(0), false
		text.Language = "eng"
		for _, one := range file.pieces(entry.from, entry.to, 0) {
			body, err := file.part(one.from, min(one.to-one.from, 1<<10))
			if err != nil {
				continue
			}
			switch one.id {
			case mkvTrackNumber:
				text.number = whole(body)
			case mkvTrackType:
				kind = whole(body)
			case mkvCodecID:
				text.codec = strings.TrimRight(string(body), "\x00")
			case mkvLanguage, mkvLanguageBCP47:
				text.Language = titled(string(body))
			case mkvName:
				text.Name = titled(string(body))
			case mkvEncodings:
				sealed = !file.mkvPacked(one, text)
			}
		}
		if text.Language == "und" {
			text.Language = ""
		}
		const captions = 17
		if kind == captions && !sealed && (strings.HasPrefix(text.codec, "S_TEXT/") || text.codec == "D_WEBVTT/SUBTITLES") {
			texts = append(texts, text)
		}
	}
	return texts
}

// mkvPacked reads how a track's captions are packed; false for one that
// can't be read.
func (file source) mkvPacked(encodings piece, text *mkvText) bool {
	for _, encoding := range file.pieces(encodings.from, encodings.to, 0) {
		for _, one := range file.pieces(encoding.from, encoding.to, 0) {
			if one.id == mkvEncryption {
				return false
			}
			if one.id != mkvCompression {
				continue
			}
			algorithm := uint64(0)
			for _, said := range file.pieces(one.from, one.to, 0) {
				body, err := file.part(said.from, min(said.to-said.from, 1<<10))
				if err != nil {
					return false
				}
				switch said.id {
				case mkvCompAlgo:
					algorithm = whole(body)
				case mkvCompSettings:
					text.head = body
				}
			}
			switch algorithm {
			case 0:
				text.deflated = true
			case 3:
			default:
				return false
			}
		}
	}
	return true
}

// mkvCaptions reads the captions the film's index leads to, each in the
// stretch of the film it stands in.
func (file source) mkvCaptions(film, index piece, texts []*mkvText, scale uint64) {
	if index.id != mkvCues {
		return
	}
	about, err := file.part(index.from, min(index.to-index.from, partMost))
	if err != nil {
		return
	}
	// The index is read whole: a long film's points at each of its pictures too.
	kept := source{from: bytes.NewReader(about), size: int64(len(about))}
	clusters := map[uint64][2]int64{} // where one's content begins, and the time it counts from
	for at, read := int64(0), 0; at < kept.size && read < 1<<20; read++ {
		point, is := kept.pieceAt(at, kept.size)
		if !is {
			return
		}
		at = point.to
		if point.id != mkvCuePoint {
			continue
		}
		for _, one := range kept.pieces(point.from, point.to, 0) {
			if one.id != mkvCueTrackPositions {
				continue
			}
			said := map[uint64]uint64{}
			for _, number := range kept.pieces(one.from, one.to, 0) {
				if text, err := kept.part(number.from, min(number.to-number.from, 8)); err == nil {
					said[number.id] = whole(text)
				}
			}
			which := slices.IndexFunc(texts, func(text *mkvText) bool { return text.number == said[mkvCueTrack] })
			beside, near := said[mkvCueRelative]
			place := said[mkvCueCluster]
			if which < 0 || texts[which].full() || !near || place >= uint64(film.to-film.from) {
				continue
			}
			cluster, known := clusters[place]
			if !known {
				cluster = file.mkvCluster(film, place)
				clusters[place] = cluster
			}
			if cluster[0] > 0 && beside < math.MaxInt32 {
				file.mkvCaption(texts[which], cluster[0]+int64(beside), film.to, cluster[1], said[mkvCueDuration], scale)
			}
		}
	}
}

// mkvCluster finds a stretch of the film: where what it holds begins, 0 for
// none, and the time its captions count from.
func (file source) mkvCluster(film piece, place uint64) [2]int64 {
	cluster, is := file.pieceAt(film.from+int64(place), film.to)
	if !is || cluster.id != mkvCluster {
		return [2]int64{}
	}
	for at, read := cluster.from, 0; at < cluster.to && read < 8; read++ {
		one, is := file.pieceAt(at, cluster.to)
		if !is {
			break
		}
		if text, err := file.part(one.from, min(one.to-one.from, 8)); one.id == mkvTimestamp && err == nil && whole(text) < 1<<50 {
			return [2]int64{cluster.from, int64(whole(text))}
		}
		at = one.to
	}
	return [2]int64{}
}

// mkvCaption reads the caption at a place: its block, and how long it is shown.
func (file source) mkvCaption(text *mkvText, at, end, base int64, length, scale uint64) {
	block, is := file.pieceAt(at, end)
	if !is || block.id != mkvBlockGroup && block.id != mkvSimpleBlock {
		return
	}
	if block.id == mkvBlockGroup {
		group := block
		for _, one := range file.pieces(group.from, group.to, 0) {
			switch one.id {
			case mkvBlock:
				block = one
			case mkvBlockDuration:
				if said, err := file.part(one.from, min(one.to-one.from, 8)); err == nil {
					length = whole(said)
				}
			}
		}
	}
	body, err := file.part(block.from, min(block.to-block.from, wordsMost))
	if err != nil {
		return
	}
	number, wide := element(body, true)
	if wide == 0 || number != text.number || len(body) < wide+3 {
		return
	}
	from := base + int64(int16(binary.BigEndian.Uint16(body[wide:])))
	body = append(slices.Clone(text.head), body[wide+3:]...)
	if text.deflated {
		reader, err := zlib.NewReader(bytes.NewReader(body))
		if err != nil {
			return
		}
		if body, err = io.ReadAll(io.LimitReader(reader, wordsMost)); err != nil {
			return
		}
	}
	if length == 0 || length > 1<<40 {
		length = 5_000_000_000 / scale
	}
	millis := func(units int64) int64 { return int64(float64(units) * float64(scale) / 1e6) }
	text.add(millis(from), millis(from+int64(length)), mkvWords(text.codec, string(body)))
}

// ssaMarks are SubStation's marks in a caption's words.
var ssaMarks = regexp.MustCompile(`\{[^}]*\}`)

// mkvWords are a caption's words as a cue writes them.
func mkvWords(codec, body string) string {
	switch codec {
	case "D_WEBVTT/SUBTITLES":
		// Its name and its place stand on two lines before them.
		_, body, _ = strings.Cut(body, "\n")
		_, body, _ = strings.Cut(body, "\n")
	case "S_TEXT/ASS", "S_TEXT/SSA":
		// Eight fields before them: its order, layer, style, speaker, three margins and effect.
		if fields := strings.SplitN(body, ",", 9); len(fields) == 9 {
			body = fields[8]
		}
		body = plain(strings.NewReplacer(`\N`, "\n", `\n`, "\n", `\h`, " ").Replace(ssaMarks.ReplaceAllString(body, "")))
	}
	return body
}

// mkvChapters reads the parts the film is divided in, of its first edition.
func (file source) mkvChapters(chapters piece) []Chapter {
	var found []Chapter
	for _, edition := range file.pieces(chapters.from, chapters.to, 0) {
		if edition.id != mkvEdition {
			continue
		}
		for _, atom := range file.pieces(edition.from, edition.to, 0) {
			if atom.id != mkvChapterAtom || len(found) >= chaptersMost {
				continue
			}
			at, title, hidden := uint64(0), "", false
			for _, one := range file.pieces(atom.from, atom.to, 0) {
				switch text, _ := file.part(one.from, min(one.to-one.from, 8)); one.id {
				case mkvChapterStart:
					at = whole(text)
				case mkvChapterHidden:
					hidden = whole(text) == 1
				case mkvChapterDisplay:
					for _, said := range file.pieces(one.from, one.to, 0) {
						if words, err := file.part(said.from, min(said.to-said.from, 1<<10)); said.id == mkvChapterString && title == "" && err == nil {
							title = titled(string(words))
						}
					}
				}
			}
			if title != "" && !hidden && at < 1<<60 {
				found = append(found, Chapter{At: int64(at / 1_000_000), Title: title})
			}
		}
		if len(found) > 0 {
			return found
		}
	}
	return nil
}
