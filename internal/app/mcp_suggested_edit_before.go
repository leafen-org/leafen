package app

import (
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A suggested edit's before is its blocks' words as they stood until it
// settled, its after the words it makes. Pending, both are read from its
// blocks as they stand; once it is accepted or rejected, they stand changed,
// so each suggestion keeps its blocks' words as it settles, whichever way it
// settles — the screen, the native API or notion-resolve-suggested-edit —
// and a settled edit reads them: its before as it was, its after the words
// it made when accepted, its before when rejected. An edit of several
// threads settles them one by one, so each block's before is as the first
// of them to settle found it, its after as the last did. Read from its
// blocks after it was accepted, the before was its new words, and new
// blocks it made were left out of its after (2026-11-29).

// suggestionSettledBlock is a block's words in a suggestion as it settled:
// before, its words as they stood ("" for a block it suggested in); after,
// with the suggestion in, written as fetch writes them.
type suggestionSettledBlock struct {
	ID     string `json:"id"`
	Before string `json:"before,omitempty"`
	After  string `json:"after"`
	Code   bool   `json:"code,omitzero"`
	// Mentions are the mentions among them, as a thread's facts keep theirs.
	Mentions []suggestionMention `json:"mentions,omitzero"`
}

// mcpSuggestedEditBlockWords are a pending suggested edit's blocks' words,
// in reading order: before, its blocks' words as they stand; after, with
// this edit's insertions in and its deletions out.
func mcpSuggestedEditBlockWords(app core.App, document *crdt.Doc, edit mcpSuggestedEdit) ([]suggestionSettledBlock, error) {
	blocks, suggested, code, err := mcpSuggestedEditBlocks(app, document, edit)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(edit.threads))
	for _, thread := range edit.threads {
		ids = append(ids, thread.ID)
	}
	words := make([]suggestionSettledBlock, 0, len(blocks))
	for _, blockID := range blocks {
		before, line := suggestionWords{}, suggestionWords{}
		for _, span := range edit.cellSpans(app, document, blockID) {
			// Words suggested away that this edit shares are its own too (page_suggestion_shared.go).
			mine := slices.Contains(ids, span.SuggestionID) ||
				slices.ContainsFunc(strings.Fields(span.SuggestionAlso), func(id string) bool { return slices.Contains(ids, id) })
			words := suggestionSpanWords(span)
			switch span.Suggestion {
			case textSuggestionInsert:
				if mine {
					line = line.with(words)
				}
			case textSuggestionDelete:
				before = before.with(words)
				if !mine {
					line = line.with(words)
				}
			default:
				if !suggested[blockID] {
					before = before.with(words)
				}
				line = line.with(words)
			}
		}
		after := line.said(func(text string, _ *commentQuoteMentionPlace) string {
			return mcpSuggestedEditWords(text, code[blockID])
		})
		words = append(words, newSuggestionSettledBlock(blockID, before, after, code[blockID]))
	}
	return words, nil
}

// mcpSuggestedEditJoinedWords are a suggested edit's before and after from
// its blocks' words: before, the blocks a break made one with the block
// before it; after, a line a block — each block's line breaks written as
// fetch writes them (mcpSuggestedEditWords).
func mcpSuggestedEditJoinedWords(blocks []suggestionSettledBlock) (string, string) {
	before, after, inCode := strings.Builder{}, make([]string, 0, len(blocks)), false
	for _, block := range blocks {
		before.WriteString(block.Before)
		after = append(after, block.After)
		inCode = inCode || block.Code
	}
	return mcpSuggestedEditWords(before.String(), inCode), strings.Join(after, "\n")
}

// mcpSuggestedEditWordsOf is a pending suggested edit's before and after, as
// the agent reads them.
func mcpSuggestedEditWordsOf(app core.App, document *crdt.Doc, edit mcpSuggestedEdit) (string, string, error) {
	blocks, err := mcpSuggestedEditBlockWords(app, document, edit)
	if err != nil {
		return "", "", err
	}
	for index := range blocks {
		blocks[index].asRead(edit.reading)
	}
	before, after := mcpSuggestedEditJoinedWords(blocks)
	return before, after, nil
}

// suggestionSettledWordsOf are a pending suggestion's blocks' words, kept as
// it settles; none when they can't be read, a settled edit then reading its
// blocks as they stand, as one settled before they were kept.
func suggestionSettledWordsOf(app core.App, row storedComment) []suggestionSettledBlock {
	thread := commentRecord{ID: row.ID, PageID: row.PageID, BlockID: row.BlockID, AuthorID: row.AuthorID, Revision: row.Revision}
	edit := mcpSuggestedEdit{pageID: row.PageID, blockID: row.BlockID, threads: []commentRecord{thread}, cell: suggestionThreadCell([]byte(row.BodyJSON))}
	// dropped errors: unread, the suggestion keeps no words, as one settled before they were kept
	document, err := loadPageTextDocument(app, row.PageID)
	if err != nil {
		return nil
	}
	blocks, err := mcpSuggestedEditBlockWords(app, document, edit)
	if err != nil {
		return nil
	}
	return blocks
}

// settledWords are a settled edit's before and after from its threads'
// kept words, taken in the order they settled — the last made first
// (settleMCPSuggestedEdit) — a block's before as the first to settle found
// it, its after as the last did; kept false when no thread kept them.
func (edit mcpSuggestedEdit) settledWords(accepted bool) (string, string, bool) {
	order, words := []string{}, map[string]suggestionSettledBlock{}
	for index := len(edit.threads) - 1; index >= 0; index-- {
		previous := -1
		for _, block := range edit.settled[edit.threads[index].ID] {
			if at := slices.Index(order, block.ID); at >= 0 {
				previous, block.Before = at, words[block.ID].Before
				words[block.ID] = block
				continue
			}
			previous++
			order, words[block.ID] = slices.Insert(order, previous, block.ID), block
		}
	}
	if len(order) == 0 {
		return "", "", false
	}
	blocks := make([]suggestionSettledBlock, len(order))
	for index, id := range order {
		blocks[index] = words[id]
	}
	before, after := mcpSuggestedEditJoinedWords(blocks)
	if !accepted {
		after = before
	}
	return before, after, true
}
