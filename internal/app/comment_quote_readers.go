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
// reads it as they read those words now, whoever wrote it, as Notion's
// discussions side view quotes them (seen 2026-12-05 under the test page, the
// owner and a guest to whom the mentioned page was closed, each one's comment
// on the line holding the mention): a mention closed to the reader as "사용
// 권한 없음", one they may open by its title — the owner read the guest's
// quote with the title, the guest the owner's with "사용 권한 없음". The
// mentions are those its first comment keeps with the quote
// (comment_quote_mentions.go), so a quote whose words lost their mark
// (comment_original_gone.go) reads so too; a thread kept before them reads
// those among the words its mark still stands on in its page's text, its
// captions and its table cells.

// commentQuoteMention is a page or database mention among a thread's words:
// its kind, its target, and its words as the page's text keeps them.
type commentQuoteMention struct {
	mention, pageID, databaseID, words string
}

// commentQuoteMentions are the page and database mentions among the words
// marked with a thread (threadID) at its places — the room's text of their
// blocks, or a caption's or a cell's runs (captions) — in order, a mention a
// format splits in two runs one.
func commentQuoteMentions(
	app core.App, document *crdt.Doc, captions *commentCaptionMarks, places []commentTextPlace, threadID string,
) ([]commentQuoteMention, error) {
	mentions := []commentQuoteMention{}
	add := func(text string, attributes map[string]any) {
		listed, _ := attributes["commentId"].(string)
		if text == "" || !slices.Contains(strings.Fields(listed), threadID) {
			return
		}
		mention, _ := attributes["mention"].(string)
		pageID, _ := attributes["pageId"].(string)
		databaseID, _ := attributes["databaseId"].(string)
		// A mention whose "mention" format was cleaned away still names its target.
		if mention == "" && pageID != "" {
			mention = "page"
		} else if mention == "" && databaseID != "" {
			mention = "database"
		}
		if !searchMentionHasNoWords(mention) || pageID == "" && databaseID == "" {
			return
		}
		next := commentQuoteMention{mention: mention, pageID: pageID, databaseID: databaseID, words: text}
		if last := len(mentions) - 1; last >= 0 && mentions[last].mention == mention &&
			mentions[last].pageID == pageID && mentions[last].databaseID == databaseID {
			mentions[last].words += text
			return
		}
		mentions = append(mentions, next)
	}
	seen := map[commentTextPlace]bool{}
	for _, place := range places {
		field := commentTextPlace{blockID: place.blockID, caption: place.caption, cell: place.cell}
		if seen[field] {
			continue
		}
		seen[field] = true
		if place.caption || place.cell > 0 {
			runs, _, found, err := captions.fieldRuns(app, place.blockID, place.cell)
			if err != nil || !found {
				return nil, err
			}
			for _, run := range runs {
				text, _ := run["text"].(string)
				add(text, run)
			}
			continue
		}
		for _, part := range document.GetText(ygoBlockTextRootPrefix + place.blockID).ToDelta() {
			if text, isText := part.Insert.(string); isText {
				add(text, part.Attributes)
			}
		}
	}
	return mentions, nil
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
	if originals.captions == nil {
		originals.captions = map[string]*commentCaptionMarks{}
	}
	captions := originals.captions[room]
	if captions == nil {
		captions = &commentCaptionMarks{pageID: room, readOnly: true}
		originals.captions[room] = captions
	}
	mentions, err := commentQuoteMentions(app, document, captions, places, record.ID)
	return anchor, mentions, err
}

// quoteMentionsFor are the mentions in a thread's quote, its first comment
// (record) in the page or database page (room) holding it: those it keeps
// (comment_quote_mentions.go), with their words where the page's text still
// holds them, and whether it keeps them; else those among the words its mark
// stands on. No quote for a reply, a suggested edit's, or one not on words.
func (originals *notionCommentOriginals) quoteMentionsFor(
	app core.App, room string, record commentRecord,
) (commentQuoteAnchor, []quoteMentionAt, bool, error) {
	anchor := commentQuoteAnchor{}
	if record.ParentID != "" || record.BlockID == "" || json.Unmarshal(record.Body, &anchor) != nil || !anchor.onWords() {
		return commentQuoteAnchor{}, nil, false, nil
	}
	if body := (suggestionThreadBody{}); json.Unmarshal(record.Body, &body) == nil && body.Suggestion.Kind != "" {
		return commentQuoteAnchor{}, nil, false, nil
	}
	stored, kept := storedCommentQuoteMentions(record.Body, anchor.Quote)
	live := []quoteMentionAt{}
	if !record.OriginalGone {
		_, found, err := originals.quoteMentions(app, room, record)
		if err != nil {
			return anchor, nil, kept, err
		}
		live = commentQuoteMentionsIn(anchor.Quote, found)
	}
	if !kept {
		return anchor, live, false, nil
	}
	for index, mention := range stored {
		for _, standing := range live {
			if standing.commentQuoteMentionPlace == mention.commentQuoteMentionPlace {
				stored[index].words = standing.words
			}
		}
	}
	return anchor, stored, true, nil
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
// writer (writerID) alone.
func (originals *notionCommentOriginals) quotesAsReadBy(
	app core.App, records []commentRecord, closes func([]mentionTarget) searchMentionCloser, writerID string,
) error {
	type quoted struct {
		index    int
		quote    string
		mentions []quoteMentionAt
		hidden   bool
	}
	found := []quoted{}
	targets := []mentionTarget{}
	for index := range records {
		anchor, mentions, kept, err := originals.quoteMentionsFor(app, records[index].PageID, records[index])
		if err != nil {
			return err
		}
		switch {
		case !kept && records[index].OriginalGone && anchor.onWords() && records[index].AuthorID != writerID:
			found = append(found, quoted{index: index, hidden: true})
		case kept || len(mentions) > 0:
			found = append(found, quoted{index: index, quote: anchor.Quote, mentions: mentions})
			targets = append(targets, quoteMentionTargets(mentions)...)
		}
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
		read, places := "", []commentQuoteMentionPlace{}
		if !thread.hidden {
			read, places = commentQuoteForReader(thread.quote, thread.mentions, closer)
		}
		if places == nil {
			places = []commentQuoteMentionPlace{}
		}
		encoded, err := json.Marshal(read)
		if err != nil {
			return err
		}
		body["quote"] = encoded
		if encoded, err = json.Marshal(places); err != nil {
			return err
		}
		body[commentQuoteMentionsPart] = encoded
		if records[thread.index].Body, err = json.Marshal(body); err != nil {
			return err
		}
	}
	return nil
}
