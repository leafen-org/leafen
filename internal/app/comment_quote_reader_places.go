package app

import (
	"encoding/json"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where a thread's words lie (its body's "quoteStart" and "quoteEnd", and its
// "quoteBlocks"') is kept in the text as it is kept, whoever left it
// (keepCommentQuoteMentions), and goes to each reader as those words lie in
// what they read: a mention before them closed to the reader is one mark
// there, so where the words begin doesn't tell how long its page's name is.
// Only a place in a block's text stays as it is for the people of the page:
// their app counts it in the page's document, which holds a mark for each
// character of such a name (unnamedMentionPlace). A public page's visitor
// has no document, and reads those too as the rest.

// quotePlace is one of a quote's places, and the runs of the text it is in.
type quotePlace struct {
	commentTextPlace
	runs []textRun
}

// quotePlaces are the places of a thread's quote a reader (writerID) is told
// of as they read their text, in the quote's order; one that stays as it is
// has no runs. None for its writer's own while its places are as they sent
// them.
func (originals *notionCommentOriginals) quotePlaces(
	app core.App, record commentRecord, quote threadQuote, readerID string,
) ([]quotePlace, error) {
	if !quote.kept && record.AuthorID == readerID {
		return nil, nil
	}
	if quote.value != "" {
		return []quotePlace{{commentTextPlace: commentTextPlace{start: *quote.QuoteStart, end: *quote.QuoteEnd}, runs: quote.runs}}, nil
	}
	listed := quote.textPlaces(record.BlockID)
	places := make([]quotePlace, 0, len(listed))
	for _, place := range listed {
		read := quotePlace{commentTextPlace: place}
		if place.caption || place.cell > 0 || readerID == "" {
			document, err := originals.text(app, record.PageID)
			if err != nil {
				return nil, err
			}
			if read.runs, _, err = commentPlaceRuns(app, document, originals.captionsOf(record.PageID), place); err != nil {
				return nil, err
			}
		}
		places = append(places, read)
	}
	return places, nil
}

// textRunTargets are what a reader's closer is asked of for a text's runs.
func textRunTargets(runs []textRun) []mentionTarget {
	targets := []mentionTarget{}
	for _, run := range runs {
		if mention, pageID, databaseID := textAttributesMention(run.attributes); mention == "database" {
			targets = append(targets, mentionTarget{mention: mention, id: databaseID})
		} else if searchMentionHasNoWords(mention) {
			targets = append(targets, mentionTarget{mention: mention, id: pageID})
		}
	}
	return targets
}

// putPlacesAsRead sets in a comment's body its places as its reader reads
// them, and whether any changed. Words no text carries now lie nowhere: with
// a mention closed to the reader in the quote (as they read it, read) or in
// what stands there, their place is the quote's own length.
func (quote threadQuote) putPlacesAsRead(
	body map[string]json.RawMessage, places []quotePlace, read string, closer searchMentionCloser,
) (bool, error) {
	reading := wordsReading{closer: func() searchMentionCloser { return closer }}
	closed := false
	for _, mention := range quote.mentions {
		closed = closed || mention.reach(closer) != mentionOpens
	}
	moved, blocks := false, append([]commentQuoteBlock(nil), quote.QuoteBlocks...)
	for index, place := range places {
		start, end := place.start, place.end
		if hides := reading.hides(place.runs); quote.gone && (hides || closed) {
			start, end = 0, len(utf16.Encode([]rune(read)))
		} else if hides {
			start, end = reading.read(place.runs).placed(place.start, place.end)
		}
		if start == place.start && end == place.end {
			continue
		}
		moved = true
		if index > 0 {
			blocks[index-1].Start, blocks[index-1].End = start, end
			continue
		}
		if err := putBodyPart(body, "quoteStart", start); err != nil {
			return false, err
		}
		if err := putBodyPart(body, "quoteEnd", end); err != nil {
			return false, err
		}
	}
	if !moved || len(blocks) == 0 {
		return moved, nil
	}
	return true, putBodyPart(body, "quoteBlocks", blocks)
}
