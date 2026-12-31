package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A thread's quote is kept as its writer read the words they chose
// (comment_text_anchor_readers.go): a page or database mention closed to the
// writer stands in it in marks, one open to them in its title. Each reader
// reads it as they read those words now, whoever wrote it, as the
// discussions side view quotes them: a mention closed to the reader as
// "사용 권한 없음", one they may open by its title — an owner reads a guest's
// quote with the title, the guest the owner's with "사용 권한 없음". The
// mentions are those its first comment keeps with the quote
// (comment_quote_mentions.go), so a quote whose words lost their mark
// (comment_original_gone.go) reads so too; a thread kept before them reads
// those among the words its mark still stands on in its page's text, its
// captions and its table cells. A thread on words of a database page's text
// value reads so too, by the value's own runs, and where its words stand is
// said in the text as its reader reads it (comment_quote_reader_places.go).

// commentQuoteMention is a page or database mention among a thread's words:
// its kind, its target, its words as the page's text keeps them, and as the
// quote read them, "" where that isn't known.
type commentQuoteMention struct {
	mention, pageID, blockID, databaseID, words, read string
}

// commentQuoteMentions are the page and database mentions among the words
// marked with a thread (threadID) at its places — the room's text of their
// blocks, or a caption's or a cell's runs (captions) — in order, a mention a
// format splits in two runs one.
func commentQuoteMentions(
	app core.App, document *crdt.Doc, captions *commentCaptionMarks, places []commentTextPlace, threadID string,
) ([]commentQuoteMention, error) {
	mentions := []commentQuoteMention{}
	seen := map[commentTextPlace]bool{}
	for _, place := range places {
		field := commentTextPlace{blockID: place.blockID, caption: place.caption, cell: place.cell}
		if seen[field] {
			continue
		}
		seen[field] = true
		runs, found, err := commentPlaceRuns(app, document, captions, place)
		if err != nil || !found {
			return nil, err
		}
		marked, _ := markedRunMentions(runs, threadID)
		mentions = append(mentions, marked...)
	}
	return mentions, nil
}

// markedRunMentions are commentQuoteMentions of one text, and whether any of
// it is marked with the thread.
func markedRunMentions(runs []textRun, threadID string) ([]commentQuoteMention, bool) {
	mentions, stands, beside := []commentQuoteMention{}, false, false
	for _, run := range runs {
		after := beside
		beside = false
		listed, _ := run.attributes["commentId"].(string)
		if run.text == "" || !slices.Contains(strings.Fields(listed), threadID) {
			continue
		}
		stands = true
		mention, pageID, databaseID := textAttributesMention(run.attributes)
		if !searchMentionHasNoWords(mention) || pageID == "" && databaseID == "" {
			continue
		}
		beside = true
		if last := len(mentions) - 1; after && mentions[last].mention == mention &&
			mentions[last].pageID == pageID && mentions[last].databaseID == databaseID {
			mentions[last].words += run.text
			continue
		}
		mentions = append(mentions, commentQuoteMention{
			mention: mention, pageID: pageID, blockID: mapString(run.attributes, "blockId"), databaseID: databaseID, words: run.text,
		})
	}
	return mentions, stands
}

// quoteMentions are the mentions among a thread's words (commentQuoteMentions)
// in the text of the page or database page (room) holding it, its first
// comment (record) — none for a suggested edit's, which marks its words its
// own way, or one not on words. A thread whose words stand in another block
// now (record's block, wordsStandingElsewhere) reads them there.
func (originals *notionCommentOriginals) quoteMentions(
	app core.App, room string, record commentRecord,
) (commentQuoteAnchor, []commentQuoteMention, error) {
	anchor := commentQuoteAnchor{}
	if record.ParentID != "" || record.BlockID == "" || json.Unmarshal(record.Body, &anchor) != nil || !anchor.onWords() {
		return anchor, nil, nil
	}
	if body := (suggestionThreadBody{}); json.Unmarshal(record.Body, &body) == nil && body.Suggestion.Kind != "" {
		return anchor, nil, nil
	}
	places := anchor.textPlaces(record.BlockID)
	if len(places) == 0 {
		return anchor, nil, nil
	}
	if places[0].blockID != record.BlockID {
		places = append(places, commentTextPlace{blockID: record.BlockID})
	}
	document, err := originals.text(app, room)
	if err != nil {
		return anchor, nil, err
	}
	mentions, err := commentQuoteMentions(app, document, originals.captionsOf(room), places, record.ID)
	return anchor, mentions, err
}

// captionsOf are a page's captions and table cells, read once.
func (originals *notionCommentOriginals) captionsOf(room string) *commentCaptionMarks {
	if originals.captions == nil {
		originals.captions = map[string]*commentCaptionMarks{}
	}
	if originals.captions[room] == nil {
		originals.captions[room] = &commentCaptionMarks{pageID: room, readOnly: true}
	}
	return originals.captions[room]
}

// threadQuote is a thread's quote, the mentions in it, and what is known of
// its words.
type threadQuote struct {
	commentQuoteAnchor
	mentions []quoteMentionAt
	// kept is whether its first comment keeps its mentions, and gone whether
	// no text carries its words now.
	kept, gone bool
	// value is the property of its database page whose text it was left on,
	// "" for a text of the page itself, and runs that text as it is kept.
	value string
	runs  []textRun
}

// quoteOf is a thread's quote, from its first comment (record) in the page
// or database page (room) holding it: the mentions are those it keeps
// (comment_quote_mentions.go), with their words where the text still holds
// them, else those among the words its mark stands on. None for a reply, a
// suggested edit's, or one with no words. One on a whole block or value
// (onWhole) has no mark: its mentions are those it keeps, else those found in
// it by what stands there now (comment_whole_quotes.go).
func (originals *notionCommentOriginals) quoteOf(app core.App, room string, record commentRecord) (threadQuote, error) {
	quote := threadQuote{}
	if record.ParentID != "" || json.Unmarshal(record.Body, &quote.commentQuoteAnchor) != nil || !quote.onWords() && !quote.onWhole() {
		return threadQuote{}, nil
	}
	if body := (suggestionThreadBody{}); json.Unmarshal(record.Body, &body) == nil && body.Suggestion.Kind != "" {
		return threadQuote{}, nil
	}
	if quote.onWhole() {
		return originals.wholeQuoteOf(app, room, record, quote)
	}
	found, err := []commentQuoteMention{}, error(nil)
	if record.BlockID == "" {
		mark, onValue := commentCellMarkOf(record)
		if !onValue {
			return threadQuote{}, nil
		}
		value, isText, err := storedCellText(app, room, mark.propertyID)
		if err != nil || !isText {
			return threadQuote{}, err
		}
		stands := false
		quote.value, quote.runs = mark.propertyID, graphTextRuns(value.spans)
		found, stands = markedRunMentions(quote.runs, record.ID)
		quote.gone = !stands
	} else if quote.gone = record.OriginalGone; !quote.gone {
		if _, found, err = originals.quoteMentions(app, room, record); err != nil {
			return quote, err
		}
	}
	live := commentQuoteMentionsIn(quote.Quote, found)
	if quote.mentions, quote.kept = storedCommentQuoteMentions(record.Body, quote.Quote); !quote.kept {
		quote.mentions = live
		return quote, nil
	}
	for index, mention := range quote.mentions {
		for _, standing := range live {
			if standing.commentQuoteMentionPlace == mention.commentQuoteMentionPlace {
				quote.mentions[index].words = standing.words
			}
		}
	}
	return quote, nil
}

// wholeQuoteOf is quoteOf of one on a whole block or value.
func (originals *notionCommentOriginals) wholeQuoteOf(app core.App, room string, record commentRecord, quote threadQuote) (threadQuote, error) {
	var err error
	if quote.mentions, quote.kept = storedCommentQuoteMentions(record.Body, quote.Quote); !quote.kept {
		quote.mentions, err = originals.wholeQuoteMentions(app, room, record, quote.Quote)
	}
	if err != nil || !holdsMentionMarks(quote.Quote) {
		return quote, err
	}
	for index, mention := range quote.mentions {
		quote.mentions[index].words = mentionedNameNow(app, mention.target(), 0)
	}
	return quote, nil
}

// quotesAsRead puts the quotes of the discussions sent to a reader (readerID)
// — listed, or answered for a change — as they read them, with where their
// mentions lie in what they read (the body's "quoteMentions"), which the app
// draws as mentions by their pages' names now. A quote whose words were gone
// before its mentions were kept says nothing of them, so it is its writer's
// alone.
func (originals *notionCommentOriginals) quotesAsRead(app core.App, readerID string, records []commentRecord) error {
	return originals.quotesAsReadBy(app, records, func(targets []mentionTarget) searchMentionCloser {
		return pageReader(readerID).closesKnowing(app, targets)
	}, readerID)
}

// quotesAsReadBy is quotesAsRead for a reader whose closer closes asks; a
// quote kept without its mentions whose words are gone is read by its
// writer (writerID, "" for a public page's visitor) alone.
func (originals *notionCommentOriginals) quotesAsReadBy(
	app core.App, records []commentRecord, closes func([]mentionTarget) searchMentionCloser, writerID string,
) error {
	type quoted struct {
		index  int
		quote  threadQuote
		hidden bool
		places []quotePlace
	}
	found := []quoted{}
	targets := []mentionTarget{}
	for index, record := range records {
		quote, err := originals.quoteOf(app, record.PageID, record)
		if err != nil {
			return err
		}
		if quote.Quote == "" {
			continue
		}
		thread := quoted{index: index, quote: quote, hidden: !quote.kept && quote.gone && record.AuthorID != writerID}
		if thread.places, err = originals.quotePlaces(app, record, quote, writerID); err != nil {
			return err
		}
		targets = append(targets, quoteMentionTargets(quote.mentions)...)
		for _, place := range thread.places {
			targets = append(targets, textRunTargets(place.runs)...)
		}
		found = append(found, thread)
	}
	if len(found) == 0 {
		return nil
	}
	closer := closes(targets)
	for _, thread := range found {
		body := map[string]json.RawMessage{}
		if json.Unmarshal(records[thread.index].Body, &body) != nil {
			continue
		}
		said, read, places := thread.quote.kept || len(thread.quote.mentions) > 0, "", []commentQuoteMentionPlace(nil)
		if !thread.hidden {
			read, places = commentQuoteForReader(thread.quote.Quote, thread.quote.mentions, closer)
		}
		if said || thread.hidden {
			if places == nil {
				places = []commentQuoteMentionPlace{}
			}
			if err := putBodyPart(body, "quote", read); err != nil {
				return err
			}
			if err := putBodyPart(body, commentQuoteMentionsPart, places); err != nil {
				return err
			}
		}
		if moved, err := thread.quote.putPlacesAsRead(body, thread.places, read, closer); err != nil {
			return err
		} else if !said && !thread.hidden && !moved {
			continue
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		records[thread.index].Body = encoded
	}
	return nil
}

// putBodyPart sets a part of a comment's body.
func putBodyPart(body map[string]json.RawMessage, part string, value any) error {
	encoded, err := json.Marshal(value)
	if err == nil {
		body[part] = encoded
	}
	return err
}
