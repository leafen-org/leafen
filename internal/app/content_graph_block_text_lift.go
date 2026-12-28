package app

import (
	"encoding/json"
	"fmt"
)

// A text block's words live in its page's collaborative document. A change
// that writes them into the block's content instead — `rich`, or the other
// forms the row block table kept (rowBodyStoredTextKeys) — gives them to the
// document as the change's text, as a new page's first body does (2026-10-15:
// a database page's paragraph written with `content.rich` showed no words,
// was exported with them, and its duplicate lost them; a page's the same).
// Where the block has words there already, what the change says its writer
// read (baseContent) tells what of them it changes, and words other than the
// block's own without it are refused (content_graph_block_text_over.go). Words
// in a form none of those keys holds — `text` as a list of spans, `rich` as a string — are refused with
// the field and its form, as a comment's body is: taken off and given to
// nothing, a paragraph written with `{"text": [{"text": …}]}` was answered
// 201 and stood empty (2026-11-29).

// liftGraphBlockStoredText takes the words out of a change's text blocks'
// contents into its text updates, unless the change gives a block's text
// itself, and says what each block's content said of its words. Words named in
// baseContent alone aren't changed.
func liftGraphBlockStoredText(input *graphMutationInput) (map[string]graphLiftedText, error) {
	given := make(map[string]struct{}, len(input.TextUpdates))
	for _, update := range input.TextUpdates {
		given[update.BlockID] = struct{}{}
	}
	lifted := map[string]graphLiftedText{}
	for index, operation := range input.Operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		if _, text := graphTextBlockTypes[operation.Block.Type]; !text {
			continue
		}
		if key, form := unreadStoredBlockText(operation.Block.Content); key != "" {
			return nil, graphRefused(errorCodeGraphInvalid, "Check the paragraph content.",
				"operations[%d].block.content.%s is %s; or give the words in textUpdates", index, key, form)
		}
		if key, form := unreadStoredBlockText(operation.Block.BaseContent); key != "" {
			return nil, graphRefused(errorCodeGraphInvalid, "Check the paragraph content.",
				"operations[%d].block.baseContent.%s is %s, as the block was read", index, key, form)
		}
		content, spans, found, err := withoutStoredBlockText(operation.Block.Content)
		if err != nil {
			return nil, err
		}
		base, _, baseFound, err := withoutStoredBlockText(operation.Block.BaseContent)
		if err != nil {
			return nil, err
		}
		if !found && !baseFound {
			continue
		}
		said, err := graphLiftedTextOf(fmt.Sprintf("operations[%d].block", index), operation.Block.Content, operation.Block.BaseContent)
		if err != nil {
			return nil, err
		}
		block := *operation.Block
		block.Content, block.BaseContent = content, base
		input.Operations[index].Block = &block
		if _, own := given[block.ID]; own || len(said.said) == 0 {
			continue
		}
		if _, twice := lifted[block.ID]; twice {
			continue
		}
		if spans = graphWordsWithoutMarks(spans); len(spans) > 0 {
			input.TextUpdates = append(input.TextUpdates, graphTextUpdate{BlockID: block.ID, Spans: spans})
		}
		lifted[block.ID] = said
	}
	return lifted, nil
}

// graphWordsWithoutMarks is a block's words given to its text without the marks
// a mention closed to their writer reads as (content_graph_reader_mentions.go),
// which `text` alone brings with no mention to give a name to.
func graphWordsWithoutMarks(spans []graphTextSpan) []graphTextSpan {
	words := make([]graphTextSpan, 0, len(spans))
	for _, span := range spans {
		if !searchMentionHasNoWords(span.Mention) {
			span.Text = withoutMentionMarks(span.Text)
		}
		if span.Text != "" || span.EmptyPiece != "" {
			words = append(words, span)
		}
	}
	return words
}

// storedBlockTextForms are the forms each key holds a block's words in, as
// databaseRowBlockTextSpans reads them.
var storedBlockTextForms = map[string]string{
	"text":                `the words as a string, {"text": "…"}`,
	"plainText":           `the words as a string`,
	"rich":                `a list of spans, each {"text": "…"} with optional marks`,
	"notionRichTextSpans": `a list of spans, each {"text": "…"} with optional marks`,
}

// unreadStoredBlockText names a key of a block's content that holds words
// in another form than its own, with that form; "" when there is none. A
// key that is null holds nothing.
func unreadStoredBlockText(raw json.RawMessage) (string, string) {
	fields := map[string]json.RawMessage{}
	if len(raw) == 0 || json.Unmarshal(raw, &fields) != nil {
		return "", ""
	}
	for _, key := range rowBodyStoredTextKeys {
		value, present := fields[key]
		if !present || string(value) == "null" {
			continue
		}
		readable := false
		switch key {
		case "text", "plainText":
			words := ""
			readable = json.Unmarshal(value, &words) == nil
		default:
			spans, typed := []map[string]any{}, []graphTextSpan{}
			readable = json.Unmarshal(value, &spans) == nil && json.Unmarshal(value, &typed) == nil
			for _, span := range spans {
				if _, words := span["text"].(string); !words {
					readable = false
				}
			}
		}
		if !readable {
			return key, storedBlockTextForms[key]
		}
	}
	return "", ""
}

// withoutStoredBlockText is a block's content without its words, and the
// words; found says whether it held any form of them.
func withoutStoredBlockText(raw json.RawMessage) (json.RawMessage, []graphTextSpan, bool, error) {
	if len(raw) == 0 {
		return raw, nil, false, nil
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &fields) != nil {
		// Content that isn't an object is checked where the block is made.
		return raw, nil, false, nil
	}
	stored := map[string]any{}
	for _, key := range rowBodyStoredTextKeys {
		value, present := fields[key]
		if !present {
			continue
		}
		var decoded any
		if json.Unmarshal(value, &decoded) == nil {
			stored[key] = decoded
		}
		delete(fields, key)
	}
	if len(stored) == 0 {
		return raw, nil, false, nil
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return nil, nil, false, err
	}
	return encoded, databaseRowBlockTextSpans(stored), true, nil
}
