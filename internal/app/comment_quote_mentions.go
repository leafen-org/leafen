package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A thread's first comment keeps, beside its quote, where the page and
// database mentions among its words lie in it (its body's "quoteMentions":
// each one's kind, target and place in the quote, in UTF-16 units — never
// its words), written by Leafen as the thread's words are marked. So a quote
// reads by its reader's access to the pages it mentions after its words are
// gone too: a page's updates show a discussion whose line was deleted with
// its quote's mention as a mention, by the page's name now, so a
// guest never reads there the name of a page closed to them that its
// writer's quote held. A thread kept before its mentions were (migration
// 917 wrote them for every thread whose words still stood) reads its
// mentions from the words its mark stands on (comment_quote_readers.go); one
// whose words were gone already reads its quote to its writer alone.

// commentQuoteMentionPlace is a page or database mention in a quote: its
// kind, its target, and where it lies in the quote, in UTF-16 units.
type commentQuoteMentionPlace struct {
	Mention    string `json:"mention"`
	PageID     string `json:"pageId,omitempty"`
	BlockID    string `json:"blockId,omitempty"`
	DatabaseID string `json:"databaseId,omitempty"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
	// Related is a row a relation's value named in the quote: no mention, so
	// the app leaves its name as plain words.
	Related bool `json:"related,omitzero"`
}

// commentQuoteMentionsPart is the body part that holds them.
const commentQuoteMentionsPart = "quoteMentions"

// quoteMentionAt is a mention in a quote and, when the page's text still
// holds it, its words there.
type quoteMentionAt struct {
	commentQuoteMentionPlace
	words string
}

// commentQuoteMentionsIn are the places in a quote of mentions found in the
// words it was left on, in turn, each as the quote read it where that is
// known (commentQuoteMention.read), else as its words or as the marks of a
// reader it was closed to or missing for; one not found is left out.
func commentQuoteMentionsIn(quote string, mentions []commentQuoteMention) []quoteMentionAt {
	units := utf16.Encode([]rune(quote))
	found := []quoteMentionAt{}
	from := 0
	for _, mention := range mentions {
		at, length := -1, 0
		for _, written := range []string{
			mention.read, mention.words, mentionMarks(closedMentionMark, mention.words), mentionMarks(missingMentionMark, mention.words),
			unnamedMentionWords(mentionClosed, true), unnamedMentionWords(mentionMissing, true),
		} {
			if at >= 0 && mention.read != "" {
				break
			}
			sought := utf16.Encode([]rune(written))
			if index := indexUTF16(units[from:], sought); index >= 0 && (at < 0 || index < at) {
				at, length = index, len(sought)
			}
		}
		if at < 0 {
			continue
		}
		start := from + at
		found = append(found, quoteMentionAt{commentQuoteMentionPlace: commentQuoteMentionPlace{
			Mention: mention.mention, PageID: mention.pageID, BlockID: mention.blockID, DatabaseID: mention.databaseID, Start: start, End: start + length,
		}, words: mention.words})
		from = start + length
	}
	return found
}

// indexUTF16 is where sought first stands in units, or -1; nothing is never found.
func indexUTF16(units, sought []uint16) int {
	if len(sought) == 0 {
		return -1
	}
	for index := 0; index+len(sought) <= len(units); index++ {
		if slices.Equal(units[index:index+len(sought)], sought) {
			return index
		}
	}
	return -1
}

// storedCommentQuoteMentions are the mentions a thread's first comment keeps
// in its quote, and whether it keeps them: one kept before it did has none.
// Places outside the quote, or out of order, are left out.
func storedCommentQuoteMentions(body json.RawMessage, quote string) ([]quoteMentionAt, bool) {
	parts := map[string]json.RawMessage{}
	if json.Unmarshal(body, &parts) != nil {
		return nil, false
	}
	raw, kept := parts[commentQuoteMentionsPart]
	if !kept {
		return nil, false
	}
	places := []commentQuoteMentionPlace{}
	if json.Unmarshal(raw, &places) != nil {
		return nil, true
	}
	length, end := len(utf16.Encode([]rune(quote))), 0
	found := make([]quoteMentionAt, 0, len(places))
	for _, place := range places {
		if place.Start < end || place.End <= place.Start || place.End > length || !searchMentionHasNoWords(place.Mention) {
			continue
		}
		end = place.End
		found = append(found, quoteMentionAt{commentQuoteMentionPlace: place})
	}
	return found, true
}

// commentQuoteForReader is a quote as its reader reads it (closes), and where
// its mentions lie in what they read: one closed to them, or missing, in one
// mark, whatever its name; one open to them by its words the page's text
// holds where the quote held a writer's marks for it, else as the quote
// holds it — the app draws it by its page's name now.
func commentQuoteForReader(quote string, mentions []quoteMentionAt, closes searchMentionCloser) (string, []commentQuoteMentionPlace) {
	if len(mentions) == 0 {
		return quote, nil
	}
	units := utf16.Encode([]rune(quote))
	read := make([]uint16, 0, len(units))
	places := make([]commentQuoteMentionPlace, 0, len(mentions))
	at := 0
	for _, mention := range mentions {
		written := string(utf16.Decode(units[mention.Start:mention.End]))
		words := written
		if reach := mention.reach(closes); reach != mentionOpens {
			words = unnamedMentionWords(reach, true)
		} else if mention.words != "" && holdsMentionMarks(written) {
			words = mention.words
		}
		read = append(read, units[at:mention.Start]...)
		place := mention.commentQuoteMentionPlace
		place.Start = len(read)
		read = append(read, utf16.Encode([]rune(words))...)
		place.End = len(read)
		places = append(places, place)
		at = mention.End
	}
	read = append(read, units[at:]...)
	return string(utf16.Decode(read)), places
}

// reach is how the mention stands to a reader, one of a block by its words.
func (place commentQuoteMentionPlace) reach(closes searchMentionCloser) mentionReach {
	return searchMentionReach(closes, place.Mention, place.PageID, place.DatabaseID, place.BlockID)
}

// target is what the place mentions.
func (place commentQuoteMentionPlace) target() mentionTarget {
	if place.Mention == "database" {
		return mentionTarget{mention: place.Mention, id: place.DatabaseID}
	}
	return mentionTarget{mention: place.Mention, id: place.PageID}
}

// quoteMentionTargets are what a reader's closer is asked of for them.
func quoteMentionTargets(mentions []quoteMentionAt) []mentionTarget {
	targets := make([]mentionTarget, 0, len(mentions))
	for _, mention := range mentions {
		targets = append(targets, mention.target())
	}
	return targets
}

// commentQuoteMentionsWithin are the page and database mentions in the
// words at a new thread's places, as the page's text (document), captions
// and cells hold them now, in order, each with its words as the quote read
// them (reading).
func commentQuoteMentionsWithin(
	app core.App, document *crdt.Doc, captions *commentCaptionMarks, places []commentTextPlace, reading commentQuoteReading,
) ([]commentQuoteMention, error) {
	mentions := []commentQuoteMention{}
	for _, place := range places {
		runs, found, err := commentPlaceRuns(app, document, captions, place)
		if err != nil || !found {
			return nil, err
		}
		mentions = append(mentions, runMentionsWithin(runs, place.start, place.end, reading.at(place))...)
	}
	return mentions, nil
}

// runMentionsWithin are commentQuoteMentionsWithin of [start, end) of one
// text.
func runMentionsWithin(runs []textRun, start, end int, reading wordsReading) []commentQuoteMention {
	mentions := []commentQuoteMention{}
	at := 0
	for _, run := range runs {
		from := at
		at += len(utf16.Encode([]rune(run.text)))
		mention, pageID, databaseID := textAttributesMention(run.attributes)
		if from >= end || at <= start || run.text == "" || !searchMentionHasNoWords(mention) || pageID == "" && databaseID == "" {
			continue
		}
		mentions = append(mentions, commentQuoteMention{
			mention: mention, pageID: pageID, blockID: mapString(run.attributes, "blockId"), databaseID: databaseID,
			words: run.text, read: reading.words(run),
		})
	}
	return mentions
}

// keepCommentQuoteMentions writes on a thread's first comment where the
// mentions among its words lie in its quote, as Leafen's own part of its
// body, and where its words stand in the text as it is kept (stands, in the
// order it names its places; nil leaves them), which its writer may have
// read shorter: no revision of the comment moves, nothing of it changes for
// its reader.
func keepCommentQuoteMentions(app core.App, threadID string, mentions []commentQuoteMention, stands []commentTextPlace) error {
	body := ""
	if err := app.DB().NewQuery(`SELECT [[body_json]] FROM {{leafen_comments}} WHERE [[id]]={:id} AND [[parent_id]]=''`).
		Bind(dbx.Params{"id": threadID}).Row(&body); err != nil {
		return err
	}
	anchor := commentQuoteAnchor{}
	if json.Unmarshal([]byte(body), &anchor) != nil || !anchor.onWords() {
		return nil
	}
	return storeCommentQuoteMentions(app, threadID, commentQuoteMentionsIn(anchor.Quote, mentions), stands)
}

// storeCommentQuoteMentions writes the mentions found in a thread's quote on
// its first comment, and where its words stand (keepCommentQuoteMentions).
func storeCommentQuoteMentions(app core.App, threadID string, found []quoteMentionAt, stands []commentTextPlace) error {
	places := make([]commentQuoteMentionPlace, 0, len(found))
	for _, mention := range found {
		places = append(places, mention.commentQuoteMentionPlace)
	}
	encoded, err := json.Marshal(places)
	if err != nil {
		return err
	}
	set, params := "'$.quoteMentions', json({:places})", dbx.Params{"places": string(encoded), "id": threadID}
	for index, place := range stands {
		start, end := "$.quoteStart", "$.quoteEnd"
		if index > 0 {
			start, end = fmt.Sprintf("$.quoteBlocks[%d].start", index-1), fmt.Sprintf("$.quoteBlocks[%d].end", index-1)
		}
		set += fmt.Sprintf(", '%s', {:start%d}, '%s', {:end%d}", start, index, end, index)
		params[fmt.Sprintf("start%d", index)], params[fmt.Sprintf("end%d", index)] = place.start, place.end
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_comments}} SET [[body_json]]=json_set([[body_json]], ` + set + `)
		WHERE [[id]]={:id} AND [[parent_id]]='' AND json_valid([[body_json]])
	`).Bind(params).Execute()
	return err
}
