package app

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// The parts of what a suggestion's thread keeps that hold words, each with
// the mentions in it apart (suggestionWords), and how they are read.

const (
	suggestionPartText     = "text"
	suggestionPartReplaced = "replaced"
	suggestionPartHead     = "head"
	suggestionPartLine     = "line:"
	suggestionPartBefore   = "before"
	suggestionPartAfter    = "after"
)

// newSuggestionFacts are the facts of a suggestion made now, of a kind, that
// holds these words.
func newSuggestionFacts(kind string, words suggestionWords) suggestionThreadFacts {
	facts := suggestionThreadFacts{Kind: kind, Mentions: []suggestionMention{}}
	facts.hold(words)
	return facts
}

// hold makes the start of these words the suggestion's text.
func (facts *suggestionThreadFacts) hold(words suggestionWords) {
	facts.holdPart(suggestionPartText, &facts.Text, words.cut(suggestionSummaryRunes))
}

// holdReplacement makes a replacement's new words its text and keeps its old
// ones apart.
func (facts *suggestionThreadFacts) holdReplacement(words suggestionReplacementWords, id string) {
	facts.hold(words.added[id])
	facts.holdPart(suggestionPartReplaced, &facts.Replaced, words.away[id].cut(suggestionSummaryRunes))
}

// holdBlocks makes these the words of a suggestion of so many new blocks.
func (facts *suggestionThreadFacts) holdBlocks(words suggestionWords, lines suggestionLines, blocks int) {
	facts.hold(words)
	facts.holdLines(lines)
	facts.Blocks = blocks
}

// holdLines makes these the words its summary lists by its blocks.
func (facts *suggestionThreadFacts) holdLines(lines suggestionLines) {
	facts.holdPart(suggestionPartHead, &facts.Head, lines.Head)
	for index := range facts.Lines {
		facts.holdPart(suggestionPartLine+strconv.Itoa(index), &facts.Lines[index], suggestionWords{})
	}
	facts.Lines = make([]string, len(lines.Lines))
	for index, line := range lines.Lines {
		facts.holdPart(suggestionPartLine+strconv.Itoa(index), &facts.Lines[index], line)
	}
}

func (facts *suggestionThreadFacts) holdPart(in string, kept *string, words suggestionWords) {
	*kept = words.text
	// One kept before its mentions were has them looked for as it is saved
	// (rewriteSuggestionThread).
	if facts.Mentions != nil {
		facts.Mentions = append(slices.DeleteFunc(slices.Clone(facts.Mentions), func(mention suggestionMention) bool {
			return mention.In == in
		}), suggestionMentionsIn(in, words)...)
	}
}

func suggestionMentionsIn(in string, words suggestionWords) []suggestionMention {
	mentions := make([]suggestionMention, len(words.mentions))
	for index, place := range words.mentions {
		mentions[index] = suggestionMention{In: in, commentQuoteMentionPlace: place}
	}
	return mentions
}

func (facts *suggestionThreadFacts) parts() []suggestionPart {
	parts := []suggestionPart{
		{in: suggestionPartText, text: &facts.Text}, {in: suggestionPartReplaced, text: &facts.Replaced}, {in: suggestionPartHead, text: &facts.Head},
	}
	for index := range facts.Lines {
		parts = append(parts, suggestionPart{in: suggestionPartLine + strconv.Itoa(index), text: &facts.Lines[index]})
	}
	return parts
}

func (block *suggestionSettledBlock) parts() []suggestionPart {
	return []suggestionPart{{in: suggestionPartBefore, text: &block.Before}, {in: suggestionPartAfter, text: &block.After}}
}

// newSuggestionSettledBlock is a block's words as a suggestion settles.
func newSuggestionSettledBlock(id string, before, after suggestionWords, code bool) suggestionSettledBlock {
	return suggestionSettledBlock{ID: id, Before: before.text, After: after.text, Code: code,
		Mentions: slices.Concat([]suggestionMention{}, suggestionMentionsIn(suggestionPartBefore, before), suggestionMentionsIn(suggestionPartAfter, after))}
}

// changedSuggestionParts writes each part's words as change makes them, and
// is where their mentions lie then.
func changedSuggestionParts(
	mentions []suggestionMention, parts []suggestionPart, change func(suggestionWords) suggestionWords,
) []suggestionMention {
	kept := []suggestionMention{}
	for _, part := range parts {
		words := plainSuggestionWords(*part.text)
		for _, mention := range mentions {
			if mention.In == part.in {
				words.mentions = append(words.mentions, mention.commentQuoteMentionPlace)
			}
		}
		words = change(words)
		*part.text = words.text
		kept = append(kept, suggestionMentionsIn(part.in, words)...)
	}
	return kept
}

// asRead puts the words a thread keeps as a reader reads them.
func (facts *suggestionThreadFacts) asRead(reading suggestionReading) {
	if facts.Mentions != nil {
		facts.Mentions = changedSuggestionParts(facts.Mentions, facts.parts(), reading.read)
	}
	for index := range facts.Settled {
		facts.Settled[index].asRead(reading)
	}
}

func (block *suggestionSettledBlock) asRead(reading suggestionReading) {
	if block.Mentions != nil {
		block.Mentions = changedSuggestionParts(block.Mentions, block.parts(), reading.read)
	}
}

// mentionsUnkept is whether some of its words were kept before the mentions
// among them were.
func (facts *suggestionThreadFacts) mentionsUnkept() bool {
	return facts.Mentions == nil || slices.ContainsFunc(facts.Settled, func(block suggestionSettledBlock) bool { return block.Mentions == nil })
}

// keepMentions keeps where the mentions among a thread's words lie, for one
// (row) kept before they were, while its page still holds them.
func (facts *suggestionThreadFacts) keepMentions(app core.App, row storedComment) {
	if !facts.mentionsUnkept() {
		return
	}
	room := firstNonempty(row.TargetID, row.PageID)
	// dropped read: a thread kept before its mentions were only; unread, it stays as it was kept
	if document, err := readPageTextDocument(app, room); err == nil {
		facts.findMentions(suggestionNamesOnPage(app, document, room, row.BlockID, row.ID, facts))
	}
}

// findMentions finds the mentions among words kept before their mentions
// were, by the names of those that stood where it was made: on its page, while
// its words are there (suggestionNamesOnPage), or as it settled
// (suggestionNamesSettled). With no such name it stays as it was kept.
func (facts *suggestionThreadFacts) findMentions(names []suggestionWords) {
	if len(names) == 0 {
		return
	}
	if facts.Mentions == nil {
		// Only what fills a summary was cut, in its last words.
		full := len([]rune(facts.Text)) >= suggestionSummaryRunes || len([]rune(facts.Replaced)) >= suggestionSummaryRunes
		facts.Mentions = changedSuggestionParts(nil, facts.parts(), func(words suggestionWords) suggestionWords {
			return suggestionWordsNaming(words.text, names, full)
		})
	}
	for index := range facts.Settled {
		if block := &facts.Settled[index]; block.Mentions == nil {
			block.Mentions = changedSuggestionParts(nil, block.parts(), func(words suggestionWords) suggestionWords {
				return suggestionWordsNaming(words.text, names, false)
			})
		}
	}
}

// suggestionNamesOnPage are the page and database mentions standing in the
// blocks a suggestion is on, each by its words.
func suggestionNamesOnPage(app core.App, document *crdt.Doc, room, blockID, suggestionID string, facts *suggestionThreadFacts) []suggestionWords {
	blocks := []string{}
	// dropped read: which more blocks to look in only; unread, those its facts name are
	_ = app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_blocks}}
		WHERE [[page_id]]={:pageId} AND json_valid([[content]])
			AND {:suggestionId} IN (json_extract([[content]], '$.suggestionId'), json_extract([[content]], '$.splitSuggestionId'))
	`).Bind(dbx.Params{"pageId": room, "suggestionId": suggestionID}).Column(&blocks)
	blocks = append(append(blocks, blockID), slices.Concat(facts.Removed, facts.Struck)...)
	for _, block := range facts.Settled {
		blocks = append(blocks, block.ID)
	}
	names := []suggestionWords{}
	for _, id := range uniqueStrings(blocks) {
		if id != "" {
			names = append(names, deltaNames(document.GetText(ygoBlockTextRootPrefix+id).ToDelta())...)
		}
	}
	if cell, _ := suggestionCellOf(facts.Field); cell > 0 {
		// dropped read: an unread cell names nothing, as a block without text
		spans, _, _ := suggestionCellSpans(app, &commentCaptionMarks{pageID: room, readOnly: true}, blockID, cell)
		for _, span := range spans {
			if words := suggestionSpanWords(span); len(words.mentions) > 0 {
				names = append(names, words)
			}
		}
	}
	return names
}

// deltaNames are the page and database mentions in a text, each by its words.
func deltaNames(text []crdt.Delta) []suggestionWords {
	names := []suggestionWords{}
	for _, part := range text {
		words, _ := part.Insert.(string)
		if name := suggestionRunWords(words, part.Attributes); len(name.mentions) > 0 {
			names = append(names, name)
		}
	}
	return names
}

// suggestionNamesSettled are the page and database mentions that stood, as
// each suggestion on a page settled, in the words it had a part in, by the
// suggestion, and by those withdrawn with it: the receipt whoever settled it
// takes that back by keeps those (page_suggestion_past.go). comment is one of
// the page's.
func suggestionNamesSettled(app core.App, comment commentRecord) map[string][]suggestionWords {
	names, receipts := map[string][]suggestionWords{}, []string{}
	// dropped read: words of a thread kept before its mentions were only; unread, it reads as it was kept
	_ = app.DB().NewQuery(`
		SELECT [[response_json]] FROM {{leafen_comment_receipts}}
		WHERE [[page_id]]=(SELECT [[page_id]] FROM {{leafen_comments}} WHERE [[id]]={:id})
			AND instr([[response_json]], '"past"') > 0 AND instr([[response_json]], '"mention"') > 0
	`).Bind(dbx.Params{"id": comment.ID}).Column(&receipts)
	for _, stored := range receipts {
		receipt := suggestionSettleReceipt{}
		if json.Unmarshal([]byte(stored), &receipt) != nil || receipt.Past == nil {
			continue
		}
		stood := []suggestionWords{}
		for _, text := range receipt.Past.Texts {
			stood = append(stood, deltaNames(text.Text)...)
		}
		for _, block := range receipt.Past.Gone {
			stood = append(stood, deltaNames(block.Text)...)
		}
		names[receipt.Comment.ID] = append(names[receipt.Comment.ID], stood...)
		for _, withdrawn := range receipt.Past.Withdrawn {
			names[withdrawn.ID] = append(names[withdrawn.ID], stood...)
		}
	}
	return names
}

// suggestionWordsNaming is a text with each name standing in it a mention, the
// longest where several begin; and in a text cut at its end, the start of one.
func suggestionWordsNaming(text string, names []suggestionWords, cut bool) suggestionWords {
	found, tail := suggestionWords{}, suggestionWords{}
	for _, name := range names {
		for letters := name.letters() - 1; cut && letters > tail.letters(); letters-- {
			if start := name.cut(letters); strings.HasSuffix(text, start.text) {
				tail = start
			}
		}
	}
	for rest := text; rest != ""; {
		at, next := len(rest), suggestionWords{}
		for _, name := range names {
			if index := strings.Index(rest, name.text); index >= 0 && (index < at || index == at && len(name.text) > len(next.text)) {
				at, next = index, name
			}
		}
		if next.text == "" && tail.text != "" && strings.HasSuffix(rest, tail.text) {
			at, next = len(rest)-len(tail.text), tail
		}
		found = found.with(plainSuggestionWords(rest[:at])).with(next)
		rest = rest[at+len(next.text):]
	}
	return found
}

// suggestionReader reads suggestions' threads for one reader.
type suggestionReader struct {
	suggestionReading
	app       core.App
	documents map[string]*crdt.Doc
	settled   map[string]map[string][]suggestionWords
}

func newSuggestionReader(app core.App, closer func() searchMentionCloser, screen bool) *suggestionReader {
	return &suggestionReader{suggestionReading: suggestionReading{closer: closer, screen: screen}, app: app,
		documents: map[string]*crdt.Doc{}, settled: map[string]map[string][]suggestionWords{}}
}

// facts are what a comment suggests as its reader reads it, when it is a
// suggestion's first one.
func (reader *suggestionReader) facts(comment commentRecord) (suggestionThreadFacts, bool) {
	facts, suggested := reader.keptFacts(comment)
	facts.Mentions = nil
	for index := range facts.Settled {
		facts.Settled[index].Mentions = nil
	}
	return facts, suggested
}

// keptFacts are facts with where the mentions among their words lie.
func (reader *suggestionReader) keptFacts(comment commentRecord) (suggestionThreadFacts, bool) {
	facts, suggested := suggestionThreadOf(comment.ParentID, comment.Body)
	if !suggested {
		return facts, false
	}
	if facts.mentionsUnkept() {
		facts.findMentions(reader.names(comment, &facts))
	}
	facts.asRead(reader.suggestionReading)
	return facts, true
}

// names are the page and database mentions that stood where a suggestion kept
// before its mentions were was made, each by its words.
func (reader *suggestionReader) names(comment commentRecord, facts *suggestionThreadFacts) []suggestionWords {
	page, names := comment.PageID, []suggestionWords{}
	document, read := reader.documents[page]
	if !read {
		// dropped read: words of a thread kept before its mentions were only; unread, it reads as it was kept
		document, _ = readPageTextDocument(reader.app, page)
		reader.documents[page] = document
	}
	if document != nil {
		names = suggestionNamesOnPage(reader.app, document, page, comment.BlockID, comment.ID, facts)
	}
	if facts.State == "" {
		return names
	}
	settled, read := reader.settled[page]
	if !read {
		settled = suggestionNamesSettled(reader.app, comment)
		reader.settled[page] = settled
	}
	return append(names, settled[comment.ID]...)
}

// body is a suggestion's first comment's body as its reader reads it.
func (reader *suggestionReader) body(comment commentRecord) (json.RawMessage, bool) {
	facts, suggested := reader.facts(comment)
	parts := map[string]json.RawMessage{}
	if !suggested || json.Unmarshal(comment.Body, &parts) != nil {
		return nil, false
	}
	parts["suggestion"] = suggestionThreadJSON(facts)
	encoded, err := json.Marshal(parts)
	return encoded, err == nil && parts["suggestion"] != nil
}

// archived puts the suggestion a comment in an archive (value) begins as its
// exporter reads it. Where its mentions lie stays with it, for whoever reads
// it where the archive is brought.
func (reader *suggestionReader) archived(value map[string]any) {
	body, _ := value["body"].(map[string]any)
	if body["suggestion"] == nil {
		return
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return
	}
	facts, suggested := reader.keptFacts(commentRecord{
		ID: mapString(value, "id"), PageID: firstNonempty(mapString(value, "targetId"), mapString(value, "pageId")),
		BlockID: mapString(value, "blockId"), ParentID: mapString(value, "parentId"), Body: raw,
	})
	part := map[string]any{}
	if suggested && json.Unmarshal(suggestionThreadJSON(facts), &part) == nil {
		body["suggestion"] = part
	}
}
