package app

import (
	"strings"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A new thread's quote is the words as its writer chose them on their
// screen, where a page or database mention closed to them stands in marks of
// its title's length (collaboration_reader_mentions.go): its places are the
// room's, its words are not. So a quote is matched against the words as the
// room keeps them and as its writer reads them; either names the same words
// (2026-12-05: a comment-only guest's comment on a line ending in a mention
// of a page closed to them was kept without its mark, nowhere on the page,
// and read as left on words taken out since). Words an agent or a move from
// Notion quotes are the room's own and match as they did. A quote kept from
// a writer to whom a mention was closed then, who may open it since, names
// the words with every page and database mention among them in marks: that
// reading matches too (the threads kept before this rule took their marks
// once, comment_closed_mention_quote_anchors.go).

// commentQuoteWords is words as a quote is compared: their runs of spaces one.
func commentQuoteWords(words string) string {
	return strings.Join(strings.Fields(words), " ")
}

// commentQuoteNames reports whether a thread's quote names the words at its
// places in a page's text (document) and captions: as the room keeps them,
// as its writer reads them (closer), or with every page and database mention
// among them closed. A place out of its text's reach, or one that cuts a
// character in two, names none.
func commentQuoteNames(
	app core.App, document *crdt.Doc, captions *commentCaptionMarks, places []commentTextPlace, quote string,
	closer func() searchMentionCloser,
) (bool, error) {
	readings := []func() searchMentionCloser{closer, everyMentionClosed}
	// The room's words, then each reading's.
	chosen := make([][]string, 1+len(readings))
	for _, place := range places {
		var units []uint16
		reads := make([][]uint16, len(readings))
		if place.caption || place.cell > 0 {
			var err error
			if units, err = captions.units(app, place); err != nil || units == nil {
				return false, err
			}
			runs, _, _, err := captions.fieldRuns(app, place.blockID, place.cell)
			if err != nil {
				return false, err
			}
			for index, reading := range readings {
				reads[index] = captionRunsAsRead(runs, reading)
			}
		} else {
			root := ygoBlockTextRootPrefix + place.blockID
			text := document.GetText(root)
			units = utf16.Encode([]rune(text.ToString()))
			delta := text.ToDelta()
			for index, reading := range readings {
				reads[index] = blockTextAsRead(delta, root, reading)
			}
		}
		if place.end > len(units) || !suggestionTextBoundary(units, place.start) || !suggestionTextBoundary(units, place.end) {
			return false, nil
		}
		chosen[0] = append(chosen[0], string(utf16.Decode(units[place.start:place.end])))
		for index, read := range reads {
			if len(read) != len(units) {
				return false, nil
			}
			chosen[index+1] = append(chosen[index+1], string(utf16.Decode(read[place.start:place.end])))
		}
	}
	for _, words := range chosen {
		if commentQuoteWords(strings.Join(words, " ")) == quote {
			return true, nil
		}
	}
	return false, nil
}

// everyMentionClosed reads every page and database mention as closed to its
// reader.
func everyMentionClosed() searchMentionCloser {
	return func(string, string) mentionReach { return mentionClosed }
}

// blockTextAsRead is a block's text as its reader reads it, in UTF-16 units,
// as long as the room's: each page or database mention closed to them in its
// marks.
func blockTextAsRead(delta []crdt.Delta, root string, closer func() searchMentionCloser) []uint16 {
	asRead := readerTextRun(func(mention, targetID string) mentionReach { return closer()(mention, targetID) })
	units := []uint16{}
	for _, part := range delta {
		text, isText := part.Insert.(string)
		if !isText {
			continue
		}
		if read, changed := asRead(crdt.TextRun{Root: root, Attributes: part.Attributes, Text: text}); changed {
			text = read
		}
		units = append(units, utf16.Encode([]rune(text))...)
	}
	return units
}

// captionRunsAsRead is a caption's or a table cell's text as its reader reads
// it, in UTF-16 units, as long as the room's: each page or database mention
// closed to them in its marks.
func captionRunsAsRead(runs []map[string]any, closer func() searchMentionCloser) []uint16 {
	units := []uint16{}
	for _, run := range runs {
		text, _ := run["text"].(string)
		mention, _ := run["mention"].(string)
		pageID, _ := run["pageId"].(string)
		databaseID, _ := run["databaseId"].(string)
		if searchMentionHasNoWords(mention) {
			if reach := searchMentionReach(closer(), mention, pageID, databaseID); reach != mentionOpens {
				text = unnamedMentionWords(reach, text, true)
			}
		}
		units = append(units, utf16.Encode([]rune(text))...)
	}
	return units
}
