package mediafacts

import (
	"fmt"
	"html"
	"io"
	"slices"
	"strings"
	"time"
)

// What a film says in time, held in the film itself: the caption tracks it was
// saved with and the parts it is divided in. The words and the times are the
// file's own; nothing is made of its sound.

// cuesMost is how many captions are read of one track, wordsMost how long one
// may be, trackMost how long all of a track's are, tracksMost how many tracks
// a film has and chaptersMost how many chapters: more are no film's. tableMost
// is the most read of a track's table of its captions.
const (
	cuesMost     = 20_000
	wordsMost    = 16 << 10
	trackMost    = 1 << 20
	tracksMost   = 32
	chaptersMost = 1_000
	tableMost    = 12*cuesMost + 64
	// readsMost and readsFor are how many times a film is read from, and for how long, before what was found is all
	// there is: one made to be read forever, or on a disk too slow for it, holds nothing up.
	readsMost = 200_000
	readsFor  = 20 * time.Second
)

// Within is what a film holds in itself.
type Within struct {
	Tracks   []Track
	Chapters []Chapter
}

// Track is a caption track: its language, "" where the film doesn't say it,
// its title where it has one, and its captions in their order.
type Track struct {
	Language, Name string
	Cues           []Cue
	long           int
}

// Cue is one caption: when it is shown, in milliseconds, and its words as
// WebVTT writes them.
type Cue struct {
	From, To int64
	Words    string
}

// Chapter is a part of a film, from a time in milliseconds to the next one's.
type Chapter struct {
	At    int64
	Title string
}

// ReadsFilm says whether films of a type are read for what they hold.
func ReadsFilm(mimeType string) bool {
	return strings.HasPrefix(mimeType, "video/") && Reads(mimeType)
}

// ReadWithin reads a film's own caption tracks and chapters. An error is one
// of reading the film, not of what it says.
func ReadWithin(from io.ReaderAt, size int64) (Within, error) {
	watched := &watching{from: &sparing{from: from, left: readsMost, until: time.Now().Add(readsFor)}}
	file := source{from: watched, size: size}
	var found Within
	if head, err := file.part(0, min(size, 12)); err == nil && len(head) == 12 {
		if string(head[:4]) == "\x1A\x45\xDF\xA3" {
			found = matroskaWithin(file)
		} else {
			found = movieWithin(file)
		}
	}
	found.Tracks = slices.DeleteFunc(found.Tracks, func(track Track) bool { return len(track.Cues) == 0 })
	return found, watched.failed
}

// sparing reads a film so many times and for so long, and then no more of it,
// as if it ended there.
type sparing struct {
	from  io.ReaderAt
	left  int
	until time.Time
}

func (film *sparing) ReadAt(buffer []byte, at int64) (int, error) {
	if film.left--; film.left < 0 || time.Now().After(film.until) {
		return 0, errShort
	}
	return film.from.ReadAt(buffer, at)
}

// WebVTT writes a track for a player.
func (track Track) WebVTT() string {
	var text strings.Builder
	text.WriteString("WEBVTT\n\n")
	for _, cue := range track.Cues {
		fmt.Fprintf(&text, "%s --> %s\n%s\n\n", vttTime(cue.From), vttTime(cue.To), cue.Words)
	}
	return text.String()
}

func vttTime(millis int64) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", millis/3_600_000, millis/60_000%60, millis/1000%60, millis%1000)
}

// full says whether a track has as many captions as are read of one.
func (track *Track) full() bool { return len(track.Cues) >= cuesMost || track.long >= trackMost }

// add puts a caption in a track, if it says anything and is shown at all.
func (track *Track) add(from, to int64, words string) {
	words = cueLines(words)
	if words == "" || from < 0 || to <= from || to > 1<<40 || track.full() {
		return
	}
	track.long += len(words)
	track.Cues = append(track.Cues, Cue{From: from, To: to, Words: words})
}

// cueLines are a caption's words as a cue may hold them: no empty line, which
// would end it, and no arrow, which would begin another's times.
func cueLines(words string) string {
	var lines []string
	for line := range strings.Lines(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(words, ""))) {
		if line = strings.TrimSpace(strings.ReplaceAll(line, "\x00", "")); line != "" {
			lines = append(lines, strings.ReplaceAll(line, "-->", "--&gt;"))
		}
	}
	return strings.Join(lines, "\n")
}

// plain are words with no marks of their own, as a cue writes them.
var plain = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// titled is a chapter's or a track's title as one line of words.
func titled(words string) string {
	return strings.Join(strings.Fields(html.UnescapeString(cueLines(words))), " ")
}
