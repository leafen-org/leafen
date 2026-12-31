package app

import (
	"fmt"
	"maps"
	"slices"
	"time"
	"unicode/utf16"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Words chosen from one line on into another and deleted while suggesting
// are one suggestion, as they are one press: the blocks chosen whole go, and
// the first and last lines, where only some of their words were chosen, stay
// without those (a removal's parts). Accepted, the blocks and the words are
// gone; the two lines stay two. Before, the press did nothing and said
// nothing. In a part the person's own suggested words are taken out of their
// suggestion, as deleting within one line does (suggestDelete), and words
// anyone suggests away already, or someone else suggests in, stay as they are.

// suggestionRemovalPartsProblem is what a removal's parts are refused for, ""
// for none.
func suggestionRemovalPartsProblem(input suggestionCreateInput) string {
	named, blocks := map[string]struct{}{}, suggestionRemovalBlockIDs(input)
	for _, part := range input.Parts {
		units, end := utf16.Encode([]rune(part.ExpectedText)), part.Offset+part.Length
		_, again := named[part.BlockID]
		named[part.BlockID] = struct{}{}
		switch {
		case again:
			return fmt.Sprintf("parts name block %q twice", part.BlockID)
		case !slices.Contains(blocks, part.BlockID):
			return fmt.Sprintf("parts name %q, which is neither blockId nor among blockIds: a part is one of the removal's blocks, which stays", part.BlockID)
		case part.Length < 1:
			return "a part covers length 1 or more units from offset: the words the removal takes from its block"
		case !suggestionTextBoundary(units, part.Offset) || !suggestionTextBoundary(units, end):
			return fmt.Sprintf("a part's offset %d and length %d fall outside its expectedText, %d UTF-16 units: the block's whole text as it is now", part.Offset, part.Length, len(units))
		}
	}
	return ""
}

func suggestionRemovalPartOf(input suggestionCreateInput, blockID string) *suggestionRemovalPart {
	for index := range input.Parts {
		if input.Parts[index].BlockID == blockID {
			return &input.Parts[index]
		}
	}
	return nil
}

// suggestionRemovalWithin are the blocks that are a piece of the one round
// them and go with it: a table's row, a column.
var suggestionRemovalWithin = map[string]struct{}{graphBlockTypeTableRow: {}, graphBlockTypeColumn: {}}

// suggestionRemoval is a removal as it is made.
type suggestionRemoval struct {
	app           core.App
	authorization commentAuthorization
	actorID, id   string
	document      *crdt.Doc
	blocks        []*suggestionRemovalBlock
	// threads are those of the suggestions its parts' words are in.
	threads map[string]storedComment
}

// suggestionRemovalBlock is a block a removal takes, or takes words from
// (part), with the kind of one that holds no words of its own.
type suggestionRemovalBlock struct {
	id, kind, suggested string
	part                *suggestionRemovalPart
	start, end          int
	runs                []suggestionTextRun
	words               suggestionWords
	edit                suggestionEdit
}

func (block *suggestionRemovalBlock) text() string { return ygoBlockTextRootPrefix + block.id }

// takes is whether the removal suggests anything of the block away.
func (block *suggestionRemovalBlock) takes() bool { return block.part == nil || block.edit.Changed }

// take adds a block of the page to the removal: whole, one that stands; in
// part, a line of text.
func (removal *suggestionRemoval) take(id string, part *suggestionRemovalPart) error {
	block := &suggestionRemovalBlock{id: id, part: part}
	if part != nil {
		var err error
		block.suggested, err = checkSuggestionBlock(removal.app, removal.authorization, id)
		removal.blocks = append(removal.blocks, block)
		return err
	}
	kind, suggested, err := suggestionPageBlock(removal.app, removal.authorization, id)
	if err != nil {
		return err
	}
	if _, within := suggestionRemovalWithin[kind]; within {
		return commentInvalid("block %q is a %s, a piece of the block round it: suggest that one away", id, kind)
	}
	if suggested != "" {
		return commentInvalid("block %q is suggested in: reject its suggestion rather than suggest it away", id)
	}
	if _, worded := suggestionBlockTypes[kind]; !worded {
		block.kind = kind
	}
	removal.blocks = append(removal.blocks, block)
	return nil
}

// read reads the blocks' words as the page holds them, a part's where the
// request names them.
func (removal *suggestionRemoval) read() error {
	removal.threads = map[string]storedComment{}
	for _, block := range removal.blocks {
		text := removal.document.GetText(block.text())
		block.runs = suggestionTextRuns(text)
		if block.part == nil {
			for _, run := range block.runs {
				block.words = block.words.with(suggestionRunWords(run.Text, run.Attributes))
			}
			continue
		}
		read := suggestionTextRead(text, block.part.ExpectedText, readerCloser(removal.app, removal.actorID))
		if current := read.text(); current != block.part.ExpectedText {
			return &suggestionTextChanged{current: current}
		}
		block.start, block.end = read.at[block.part.Offset], read.at[block.part.Offset+block.part.Length]
		near, err := suggestionThreadsNear(removal.app, removal.authorization.Target, block.runs, block.start, block.end, block.suggested)
		if err != nil {
			return err
		}
		maps.Copy(removal.threads, near)
	}
	return nil
}

// mark suggests the blocks' words away.
func (removal *suggestionRemoval) mark(transaction *crdt.Transaction) {
	// Only their own suggested words are theirs to take out: a removal grows no other suggestion.
	own := func(id, kind string) bool {
		body, isSuggestion := pageSuggestionThread(removal.threads[id])
		return isSuggestion && kind == textSuggestionInsert && body.Suggestion.State == "" &&
			!removal.threads[id].Resolved && removal.threads[id].AuthorID == removal.actorID
	}
	for _, block := range removal.blocks {
		text := transaction.GetText(block.text())
		if block.part == nil {
			markSuggestionRemoval(text, transaction, block.runs, removal.id)
			continue
		}
		block.edit = suggestDelete(transaction, text, block.runs, block.start, block.end, removal.id, own)
	}
}

func (removal *suggestionRemoval) changes() bool {
	return slices.ContainsFunc(removal.blocks, func(block *suggestionRemovalBlock) bool {
		return block.takes() || len(block.edit.Revised) > 0
	})
}

// reviseOwn brings the person's own suggestions whose words the parts took
// out up to what they hold, and answers with the first of them.
func (removal *suggestionRemoval) reviseOwn() (string, error) {
	revised, now := "", time.Now().UTC()
	for _, block := range removal.blocks {
		if len(block.edit.Revised) == 0 {
			continue
		}
		texts, lines, err := suggestionThreadTexts(removal.app, removal.authorization.Target.ID, removal.document, block.text(),
			func(id string) string { return removal.threads[id].BlockID }, block.edit.Revised)
		if err != nil {
			return "", err
		}
		words := suggestionReplacementWordsOf(removal.document.GetText(block.text()))
		for _, id := range block.edit.Revised {
			if removal.threads[id], err = reviseSuggestionThread(removal.app, removal.threads[id], texts, words, lines, now); err != nil {
				return "", err
			}
			revised = firstNonempty(revised, id)
		}
	}
	if revised == "" {
		return "", nil
	}
	return revised, advanceCommentPageRevision(removal.app, removal.authorization.Target.StoragePageID)
}

// facts are what the removal's thread keeps, and the block it is on: the
// first it takes anything of, "" where that is none.
func (removal *suggestionRemoval) facts() (suggestionThreadFacts, string) {
	texts, kinds, first := []suggestionWords{}, []string{}, ""
	removed, struck := []string{}, []string{}
	for _, block := range removal.blocks {
		if !block.takes() {
			continue
		}
		if first = firstNonempty(first, block.id); block.part != nil {
			block.words = suggestionTexts(removal.document.GetText(block.text()))[removal.id]
		}
		texts, kinds = append(texts, block.words), append(kinds, block.kind)
		if block.part == nil {
			removed = append(removed, block.id)
		} else {
			struck = append(struck, block.id)
		}
	}
	text, lines := suggestionRemovalLines(texts)
	facts := newSuggestionFacts(textSuggestionDelete, text)
	facts.holdLines(suggestionLines{Lines: lines})
	facts.Removed, facts.Struck = removed, struck
	if slices.ContainsFunc(kinds, func(kind string) bool { return kind != "" }) {
		facts.Types = kinds
	}
	return facts, first
}

// removal is whether a suggestion suggests blocks away, or words across them.
func (facts *suggestionThreadFacts) removal() bool {
	return len(facts.Removed) > 0 || len(facts.Struck) > 0
}

// suggestionRemovalTakes is whether a removal still has something to take: a
// block of the page, or words in a line that stays.
func suggestionRemovalTakes(app core.App, room, id string, facts suggestionThreadFacts) (bool, error) {
	document, err := readPageTextDocument(app, room)
	if err != nil {
		return false, err
	}
	for _, blockID := range facts.Struck {
		if suggestionTexts(document.GetText(ygoBlockTextRootPrefix + blockID))[id].text != "" {
			return true, nil
		}
	}
	if len(facts.Removed) == 0 {
		return false, nil
	}
	ids := make([]any, len(facts.Removed))
	for index, blockID := range facts.Removed {
		ids[index] = blockID
	}
	standing := 0
	err = app.DB().Select("COUNT(*)").From("leafen_blocks").Where(dbx.HashExp{"page_id": room, "id": ids}).Row(&standing)
	return standing > 0, err
}
