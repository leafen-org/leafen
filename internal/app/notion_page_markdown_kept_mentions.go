package app

import (
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A page's Markdown says a mention by what it names as that stands to its
// reader: a page or a database by its name now, or by its address alone where
// they can't open it, a person by their name now, a day by its date. The page
// keeps the words the mention was written with, so what a change says of a
// mention it brings back is no change of its words. Until 2026-12-30 it was
// taken for one in a table and in a caption, which are merged with what others
// wrote by their letters: a row naming a page its writer can't open, or
// someone who has another name since, was written again with every change of
// the page, found to hold other words than those it was read with, and refused
// as if someone else were editing the page; words put before a person or a day
// went into the mention, after its "@". A mention keeps the words its block
// holds for it, as a change through the app keeps them
// (content_graph_writer_mentions.go), and its writer reads them no more than
// before: what they read next is said as it stands to them again.

// keptMentionWords are the words a block keeps for its mentions, by what each
// names (keptMentionKey), in the block's order.
type keptMentionWords map[string][]string

// keptMentionKey is what a mention names, whatever its words: "" for one its
// Markdown says by its words, and for a text that is no mention.
func keptMentionKey(span graphTextSpan) string {
	switch span.Mention {
	case "page", "database":
		return restoredNameKey(span.Mention, span.PageID, span.BlockID, span.DatabaseID)
	case "person":
		return restoredNameKey(span.Mention, span.UserID, "", "")
	case "date":
		return restoredNameKey(span.Mention, span.Date, span.DateEnd, span.DateTimeZone)
	case "custom_emoji":
		return restoredNameKey(span.Mention, span.CustomEmojiID, "", "")
	}
	return ""
}

func (kept keptMentionWords) take(spans []graphTextSpan) {
	for _, span := range spans {
		if key := keptMentionKey(span); key != "" {
			kept[key] = append(kept[key], span.Text)
		}
	}
}

// put gives each of a block's mentions the words it keeps, those of one named
// more than once in their order; written tells which of them to give.
func (kept keptMentionWords) put(fields [][]graphTextSpan, written func(graphTextSpan) bool) {
	next := map[string]int{}
	for _, spans := range fields {
		for index := range spans {
			key := keptMentionKey(spans[index])
			words := kept[key]
			if len(words) == 0 {
				continue
			}
			if written(spans[index]) {
				spans[index].Text = words[min(next[key], len(words)-1)]
			}
			next[key]++
		}
	}
}

// mentionedFields are a block's content's texts that hold mentions of their
// own, a table row's cells or a caption, and what puts them back in it.
func mentionedFields(blockType string, content json.RawMessage) (fields [][]graphTextSpan, back func() (json.RawMessage, error)) {
	key := "caption"
	if blockType == graphBlockTypeTableRow {
		key = "cells"
	}
	held := map[string]json.RawMessage{}
	if json.Unmarshal(content, &held) != nil || len(held[key]) == 0 {
		return nil, nil
	}
	if key == "cells" {
		if json.Unmarshal(held[key], &fields) != nil {
			return nil, nil
		}
	} else {
		caption := []graphTextSpan{}
		if json.Unmarshal(held[key], &caption) != nil {
			return nil, nil
		}
		fields = [][]graphTextSpan{caption}
	}
	return fields, func() (json.RawMessage, error) {
		var value any = fields
		if key == "caption" {
			value = fields[0]
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		held[key] = encoded
		return json.Marshal(held)
	}
}

// notionMarkdownKeptMentions prepares the mentions of a change of a page's
// Markdown (prepare), each that a block of the page keeps by the words it has
// there, in what the change writes and in what it was read from; page is the
// page written, none before it is made, and doc its blocks as the change
// finds them.
func notionMarkdownKeptMentions(
	app core.App, page *core.Record, doc *crdt.Doc, input graphMutationInput,
	prepare func(graphMutationInput) (graphMutationInput, error),
) (graphMutationInput, error) {
	input, err := prepare(input)
	if err != nil || page == nil || doc == nil {
		return input, err
	}
	if err := keepTextMentionWords(app, page.Id, input.TextUpdates); err != nil {
		return graphMutationInput{}, err
	}
	written, err := keepBlocksMentionWords(doc, input.Operations, anyMention)
	if err != nil {
		return graphMutationInput{}, err
	}
	if err := keepReadMentionWords(written, prepare); err != nil {
		return graphMutationInput{}, err
	}
	return input, keepMovedMentionWords(app, page.Id, doc, input)
}

// keepBlocksMentionWords gives the mentions of the blocks a change writes that
// written tells of the words those blocks keep, doc the page's blocks as the
// change finds them, and answers those written over what they were read from.
func keepBlocksMentionWords(doc *crdt.Doc, operations []graphOperation, written func(graphTextSpan) bool) ([]*keptMentionBlock, error) {
	kept, blocks := []*keptMentionBlock{}, doc.GetMap(ygoBlockMetadataRoot)
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		value, there := blocks.Get(operation.Block.ID)
		if !there {
			continue
		}
		stored, err := structuralMetadataEntry(value)
		if err != nil {
			return nil, err
		}
		block, err := keepBlockMentionWords(stored, operation.Block, written)
		if err != nil {
			return nil, err
		}
		if block != nil {
			kept = append(kept, block)
		}
	}
	return kept, nil
}

// keepTextMentionWords gives the mentions of the texts a change writes that
// its writer can't open, whose words are nothing they said, those their
// blocks keep.
func keepTextMentionWords(app core.App, pageID string, updates []graphTextUpdate) error {
	var texts *crdt.Doc // the page's texts, read for the first that holds one
	for _, update := range updates {
		if update.BlockID == "" || !hasMention(update.Spans, unnamedMention) {
			continue
		}
		if texts == nil {
			var err error
			if texts, _, err = readPageText(app, pageID); err != nil || texts == nil {
				return err
			}
		}
		kept := keptMentionWords{}
		stored, _ := rowPageBlockTextAsItStands(texts, update.BlockID, true)
		kept.take(stored)
		kept.put([][]graphTextSpan{update.Spans}, unnamedMention)
	}
	return nil
}

func hasMention(spans []graphTextSpan, is func(graphTextSpan) bool) bool {
	for _, span := range spans {
		if is(span) {
			return true
		}
	}
	return false
}

func anyMention(graphTextSpan) bool { return true }

// unnamedMention tells a mention of a page or a database its writer can't
// open, whose words are nothing they said.
func unnamedMention(span graphTextSpan) bool {
	return searchMentionHasNoWords(span.Mention) && span.Text == notionUnresolvedMentionTitle
}

// keepMovedMentionWords gives the mentions a change puts in a block that kept
// none of them, by a writer who can't open what they name, the words of those
// it takes out of another: a table's rows put in another order are written
// over each other's, and one that named such a page was "Untitled" for
// everyone once the page was gone. Each goes with one mention, so that one its
// writer adds, or copies, still says nothing they couldn't read.
func keepMovedMentionWords(app core.App, pageID string, doc *crdt.Doc, input graphMutationInput) error {
	unnamed := func(fields [][]graphTextSpan) bool {
		return slices.ContainsFunc(fields, func(spans []graphTextSpan) bool { return hasMention(spans, unnamedMention) })
	}
	needed := slices.ContainsFunc(input.TextUpdates, func(update graphTextUpdate) bool { return hasMention(update.Spans, unnamedMention) }) ||
		slices.ContainsFunc(input.Operations, func(operation graphOperation) bool {
			return operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil && unnamed(writtenMentionFields(operation.Block))
		})
	if !needed {
		return nil
	}
	moved, err := takenOutMentionWords(app, pageID, doc, input)
	if err != nil || len(moved) == 0 {
		return err
	}
	for _, update := range input.TextUpdates {
		moved.hand([][]graphTextSpan{update.Spans})
	}
	for _, operation := range input.Operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		fields, back := mentionedFields(operation.Block.Type, operation.Block.Content)
		if back == nil || !unnamed(fields) {
			continue
		}
		moved.hand(fields)
		if operation.Block.Content, err = back(); err != nil {
			return err
		}
	}
	return nil
}

// changeWritesBlock tells whether a change writes or moves a block of its own.
func changeWritesBlock(input graphMutationInput, blockID string) bool {
	return slices.ContainsFunc(input.Operations, func(operation graphOperation) bool {
		return operation.Block != nil && operation.Block.ID == blockID || operation.Move != nil && operation.Move.BlockID == blockID
	})
}

func writtenMentionFields(block *graphBlock) [][]graphTextSpan {
	fields, _ := mentionedFields(block.Type, block.Content)
	return fields
}

// hand gives each mention its writer can't open one of the words, which goes
// with it.
func (kept keptMentionWords) hand(fields [][]graphTextSpan) {
	for _, spans := range fields {
		for index := range spans {
			key := keptMentionKey(spans[index])
			if unnamedMention(spans[index]) && len(kept[key]) > 0 {
				spans[index].Text, kept[key] = kept[key][0], kept[key][1:]
			}
		}
	}
}

// takenOutMentionWords are the words of the mentions of pages and databases a
// change takes out of the page's blocks: those of a block it deletes, and of
// one it writes those it names no more.
func takenOutMentionWords(app core.App, pageID string, doc *crdt.Doc, input graphMutationInput) (keptMentionWords, error) {
	texts, _, err := readPageText(app, pageID)
	if err != nil {
		return nil, err
	}
	taken := keptMentionWords{}
	out := func(stored, written [][]graphTextSpan) {
		still := map[string]int{}
		for _, spans := range written {
			for _, span := range spans {
				still[keptMentionKey(span)]++
			}
		}
		for _, spans := range stored {
			for _, span := range spans {
				key := keptMentionKey(span)
				if !searchMentionHasNoWords(span.Mention) || unnamedMention(span) {
					continue
				}
				if still[key] > 0 {
					still[key]--
					continue
				}
				taken.take([]graphTextSpan{span})
			}
		}
	}
	textOf := func(blockID string) [][]graphTextSpan {
		if texts == nil || blockID == "" {
			return nil
		}
		spans, _ := rowPageBlockTextAsItStands(texts, blockID, true)
		return [][]graphTextSpan{spans}
	}
	blocks, inside := map[string]structuralBlockMetadata{}, map[string][]string{}
	for id, value := range doc.GetMap(ygoBlockMetadataRoot).Entries() {
		if blocks[id], err = structuralMetadataEntry(value); err != nil {
			return nil, err
		}
		inside[blocks[id].ParentID] = append(inside[blocks[id].ParentID], id)
	}
	fieldsOf := func(blockID string) ([][]graphTextSpan, error) {
		stored, there := blocks[blockID]
		if !there {
			return nil, nil
		}
		encoded, err := json.Marshal(stored.Content)
		if err != nil {
			return nil, err
		}
		fields, _ := mentionedFields(stored.Type, encoded)
		return fields, nil
	}
	for _, operation := range input.Operations {
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
			fields, err := fieldsOf(operation.Block.ID)
			if err != nil {
				return nil, err
			}
			out(fields, writtenMentionFields(operation.Block))
		case operation.Kind == graphOperationKindDeleteBlock && operation.Deletion != nil:
			// A block goes with those inside it, but one the change keeps elsewhere.
			for going := []string{operation.Deletion.BlockID}; len(going) > 0; going = going[1:] {
				if going[0] != operation.Deletion.BlockID && changeWritesBlock(input, going[0]) {
					continue
				}
				fields, err := fieldsOf(going[0])
				if err != nil {
					return nil, err
				}
				out(fields, nil)
				out(textOf(going[0]), nil)
				going = append(going, inside[going[0]]...)
			}
		}
	}
	for _, update := range input.TextUpdates {
		out(textOf(update.BlockID), [][]graphTextSpan{update.Spans})
	}
	return taken, nil
}

// keptMentionBlock is a block a change writes whose mentions keep their
// words: those it keeps, and what it was read from.
type keptMentionBlock struct {
	block *graphBlock
	kept  keptMentionWords
	read  [][]graphTextSpan
	back  func() (json.RawMessage, error)
}

// keepBlockMentionWords gives the mentions of what a change writes of a block
// that written tells of the words the block keeps, and answers what it was
// read from, none where the block keeps no mention or the change says none.
func keepBlockMentionWords(stored structuralBlockMetadata, block *graphBlock, written func(graphTextSpan) bool) (*keptMentionBlock, error) {
	encoded, err := json.Marshal(stored.Content)
	if err != nil {
		return nil, err
	}
	held, _ := mentionedFields(stored.Type, encoded)
	kept := keptMentionWords{}
	for _, spans := range held {
		kept.take(spans)
	}
	if len(kept) == 0 {
		return nil, nil
	}
	if fields, back := mentionedFields(block.Type, block.Content); back != nil {
		kept.put(fields, written)
		if block.Content, err = back(); err != nil {
			return nil, err
		}
	}
	read, back := mentionedFields(block.Type, block.BaseContent)
	if back == nil {
		return nil, nil
	}
	return &keptMentionBlock{block: block, kept: kept, read: read, back: back}, nil
}

// keepReadMentionWords gives the mentions of what a change's blocks were read
// from the words the blocks keep. They stand there as their Markdown names
// them, by the addresses their writer knows them by, till they are named as
// those written are: all at once, as each asks who may open what it names.
func keepReadMentionWords(blocks []*keptMentionBlock, prepare func(graphMutationInput) (graphMutationInput, error)) error {
	read, places := []graphTextSpan{}, []*graphTextSpan{}
	for _, block := range blocks {
		for _, spans := range block.read {
			for index := range spans {
				if key := keptMentionKey(spans[index]); key != "" && len(block.kept[key]) == 0 {
					read, places = append(read, spans[index]), append(places, &spans[index])
				}
			}
		}
	}
	if len(read) > 0 {
		named, err := prepare(graphMutationInput{TextUpdates: []graphTextUpdate{{Spans: read}}})
		// What was read may be nothing its reader could write now: the change
		// is judged by what it writes, and such a one stays as it was read.
		if err != nil && !mentionRefused(err) {
			return err
		}
		if err == nil && len(named.TextUpdates) == 1 && len(named.TextUpdates[0].Spans) == len(places) {
			for index, span := range named.TextUpdates[0].Spans {
				*places[index] = span
			}
		}
	}
	for _, block := range blocks {
		block.kept.put(block.read, anyMention)
		var err error
		if block.block.BaseContent, err = block.back(); err != nil {
			return err
		}
	}
	return nil
}

// mentionRefused tells a mention that can't be written from a read of the
// database that failed.
func mentionRefused(err error) bool {
	refused, mention := (*graphRequestError)(nil), (*notionMentionRefusal)(nil)
	return errors.As(err, &refused) || errors.As(err, &mention)
}
