package app

import (
	"slices"
	"strings"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A new thread's quote is the words as its writer chose them on their
// screen, where a page or database mention closed to them stands in marks:
// in a block's text, which the app reads in the page's document, one for
// each character of its title (collaboration_reader_mentions.go), in a
// caption, a table cell or a database page's text one alone, as in every
// other answer (unnamedMentionWords). So a quote is matched against the
// words as they are kept and as its writer reads them; either names the same
// words (2026-12-05: a comment-only guest's comment on a line ending in a
// mention of a page closed to them was kept without its mark, nowhere on the
// page, and read as left on words taken out since), and its places, counted
// in what its writer read, are kept as the places of those words. Words an
// agent or a move from Notion quotes are the kept ones and match as they
// did. A quote kept from a writer to whom a mention was closed then, who may
// open it since, names the words with every page and database mention among
// them in marks: that reading matches too (the threads kept before this rule
// took their marks once, comment_closed_mention_quote_anchors.go).

// commentQuoteWords is words as a quote is compared: their runs of spaces one.
func commentQuoteWords(words string) string {
	return strings.Join(strings.Fields(words), " ")
}

// textRun is a run of a text with its formatting: of a block's text, a
// caption, a table cell or a database page's value.
type textRun struct {
	text       string
	attributes map[string]any
}

// graphTextRuns are a value's spans as such runs.
func graphTextRuns(spans []graphTextSpan) []textRun {
	runs := make([]textRun, 0, len(spans))
	for _, span := range spans {
		runs = append(runs, textRun{text: span.Text, attributes: map[string]any{
			"mention": span.Mention, "pageId": span.PageID, "databaseId": span.DatabaseID, "commentId": span.CommentID,
		}})
	}
	return runs
}

// wordsAsRead is a text as someone reads it, in UTF-16 units, and where each
// of them, and last its end, stands in the text as it is kept.
type wordsAsRead struct {
	units []uint16
	at    []int
}

// text is what was read, in words.
func (read wordsAsRead) text() string { return string(utf16.Decode(read.units)) }

// wordsReading is how a text is read: each page or database mention closed
// to its reader (closer; none closes a mention, the text as it is kept) in
// one mark, or, inPlace, in one for each unit of its words.
type wordsReading struct {
	closer  func() searchMentionCloser
	inPlace bool
}

// words are a run's as read.
func (reading wordsReading) words(run textRun) string {
	if reading.closer == nil {
		return run.text
	}
	if !searchMentionHasNoWords(mapString(run.attributes, "mention")) {
		return run.text
	}
	reach := attributesMentionReach(reading.closer(), run.attributes)
	switch {
	case reach == mentionOpens:
		return run.text
	case reading.inPlace:
		return unnamedMentionPlace(reach, run.text)
	}
	return unnamedMentionWords(reach, true)
}

// read is a text's runs as read.
func (reading wordsReading) read(runs []textRun) wordsAsRead {
	read, kept := wordsAsRead{}, 0
	for _, run := range runs {
		words, length := utf16.Encode([]rune(reading.words(run))), len(utf16.Encode([]rune(run.text)))
		for index := range words {
			read.at = append(read.at, kept+min(index, length))
		}
		read.units = append(read.units, words...)
		kept += length
	}
	read.at = append(read.at, kept)
	return read
}

// hides reports whether any of a text's runs reads as other than it is kept.
func (reading wordsReading) hides(runs []textRun) bool {
	return slices.ContainsFunc(runs, func(run textRun) bool { return reading.words(run) != run.text })
}

// placed is where a stretch of the text as kept lies in what is read: a
// mention it begins or ends in, whole.
func (read wordsAsRead) placed(start, end int) (int, int) {
	from, to := 0, len(read.units)
	for index, at := range read.at {
		if at <= start {
			from = index
		}
		if at >= end {
			to = index
			break
		}
	}
	return min(from, to), to
}

// commentQuoteReading is how the words a quote names are read: a block's
// text, and what isn't in the page's document (a caption, a cell).
type commentQuoteReading struct{ text, field wordsReading }

// at is how the text at a place is read.
func (reading commentQuoteReading) at(place commentTextPlace) wordsReading {
	if place.caption || place.cell > 0 {
		return reading.field
	}
	return reading.text
}

// commentQuoteReadings are the readings a quote may name its words in: as
// they are kept, as its writer reads them, and with every mention closed —
// each as the app reads them, as an answer gives them, and as an app opened
// before every answer gave a mention one mark did.
func commentQuoteReadings(closer func() searchMentionCloser) []commentQuoteReading {
	readings := []commentQuoteReading{{}}
	for _, closes := range []func() searchMentionCloser{closer, everyMentionClosed} {
		one, inPlace := wordsReading{closer: closes}, wordsReading{closer: closes, inPlace: true}
		readings = append(readings,
			commentQuoteReading{text: inPlace, field: one}, commentQuoteReading{text: one, field: one},
			commentQuoteReading{text: inPlace, field: inPlace})
	}
	return readings
}

// everyMentionClosed reads every page and database mention as closed to its
// reader.
func everyMentionClosed() searchMentionCloser {
	return func(string, string) mentionReach { return mentionClosed }
}

// commentPlaceRuns are the runs of the text a place is in, and whether the
// page holds it.
func commentPlaceRuns(
	app core.App, document *crdt.Doc, captions *commentCaptionMarks, place commentTextPlace,
) ([]textRun, bool, error) {
	runs := []textRun{}
	if place.caption || place.cell > 0 {
		listed, _, found, err := captions.fieldRuns(app, place.blockID, place.cell)
		if err != nil || !found {
			return nil, false, err
		}
		for _, run := range listed {
			text, _ := run["text"].(string)
			runs = append(runs, textRun{text: text, attributes: run})
		}
		return runs, true, nil
	}
	for _, part := range document.GetText(ygoBlockTextRootPrefix + place.blockID).ToDelta() {
		text, isText := part.Insert.(string)
		if !isText {
			text = " " // What isn't text takes one place.
		}
		runs = append(runs, textRun{text: text, attributes: part.Attributes})
	}
	return runs, true, nil
}

// commentQuoteStands are the places, in a page's text (document) and
// captions as they are kept, of the words a thread's quote names, and how it
// read them: as they are kept, as its writer reads them (closer), or with
// every page and database mention among them closed (commentQuoteReadings).
// None for a place out of its text's reach, or one that cuts a character in
// two.
func commentQuoteStands(
	app core.App, document *crdt.Doc, captions *commentCaptionMarks, places []commentTextPlace, quote string,
	closer func() searchMentionCloser,
) ([]commentTextPlace, commentQuoteReading, error) {
	texts := make([][]textRun, len(places))
	for index, place := range places {
		runs, found, err := commentPlaceRuns(app, document, captions, place)
		if err != nil || !found {
			return nil, commentQuoteReading{}, err
		}
		texts[index] = runs
	}
	for _, reading := range commentQuoteReadings(closer) {
		stands, chosen := make([]commentTextPlace, 0, len(places)), make([]string, 0, len(places))
		for index, place := range places {
			words, start, end, there := reading.at(place).chosen(texts[index], place.start, place.end)
			if !there {
				break
			}
			place.start, place.end = start, end
			stands, chosen = append(stands, place), append(chosen, words)
		}
		if len(stands) < len(places) || commentQuoteWords(strings.Join(chosen, " ")) != quote {
			continue
		}
		for _, place := range stands {
			if place.caption || place.cell > 0 {
				if units, err := captions.units(app, place); err != nil || units == nil {
					return nil, commentQuoteReading{}, err
				}
			}
		}
		return stands, reading, nil
	}
	return nil, commentQuoteReading{}, nil
}

// chosen are the words at [start, end) of a text as it is read, and where
// they stand in it as it is kept; none out of its reach, or where an end
// cuts a character, or a mention closed to its reader, in two.
func (reading wordsReading) chosen(runs []textRun, start, end int) (string, int, int, bool) {
	read := reading.read(runs)
	if end < start || !suggestionTextBoundary(read.units, start) || !suggestionTextBoundary(read.units, end) ||
		reading.cuts(runs, start) || reading.cuts(runs, end) {
		return "", 0, 0, false
	}
	return string(utf16.Decode(read.units[start:end])), read.at[start], read.at[end], true
}

// cuts reports whether a place, read inPlace, is inside a closed mention's
// marks. The app chooses a mention whole, so such a place was counted in an
// answer's text, one mark to a mention, and is looked for there: the quote of
// a line ending in one was kept as ending in its name's first letter.
func (reading wordsReading) cuts(runs []textRun, place int) bool {
	if !reading.inPlace {
		return false
	}
	at := 0
	for _, run := range runs {
		length := len(utf16.Encode([]rune(run.text)))
		if at < place && place < at+length {
			return reading.words(run) != run.text
		}
		at += length
	}
	return false
}
