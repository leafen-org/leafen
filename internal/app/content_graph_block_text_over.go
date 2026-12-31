package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"unicode/utf16"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Words a change gives a text block that has words already, in the block's
// content (content_graph_block_text_lift.go). They were left out with no
// word: a to-do checked and reworded in one change was answered 201, checked,
// and read as before. What the block's baseContent says its writer read is
// what the change is told by: what differs from it is written into the page's
// text as the letters taken and the letters put in, so what others typed since,
// and what one types at that moment, stays where it is, with the rest's
// formatting, comments and open suggestions. Without it, words other than the
// block's own are refused: the writer may not have seen what they would
// replace. So a change's words are written, or are the words there, or are
// refused.

// graphLiftedText is what one block's content says of its words.
type graphLiftedText struct {
	// at names the block in the change: operations[2].block.
	at string
	// said are the content's words, in each form it gives them.
	said []graphLiftedWords
	// read are the words baseContent says the writer read; told says it gave any.
	read []graphTextSpan
	told bool
	// key is the field the change's words are in, and next those words, when
	// it was told by what the writer read.
	key  string
	next []graphTextSpan
	// updated says the words are the change's text update's, whole, written by
	// the ones read: page Markdown's (graph_text_in_place.go).
	updated bool
}

// graphLiftedWords are the words a field of a block's content holds.
type graphLiftedWords struct {
	key    string
	spans  []graphTextSpan
	marked bool
}

// graphContentWords reads the words of a block's content, in each form it
// gives them in; one that is null gives none.
func graphContentWords(raw json.RawMessage) []graphLiftedWords {
	fields := map[string]json.RawMessage{}
	if len(raw) == 0 || json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	words := []graphLiftedWords{}
	for _, key := range []string{"notionRichTextSpans", "rich", "text", "plainText"} {
		value, present := fields[key]
		if !present || string(value) == "null" {
			continue
		}
		if key == "text" || key == "plainText" {
			text := ""
			if json.Unmarshal(value, &text) != nil {
				continue
			}
			spans := []graphTextSpan{}
			if text != "" {
				spans = append(spans, graphTextSpan{Text: text})
			}
			words = append(words, graphLiftedWords{key: key, spans: spans})
			continue
		}
		spans := []graphTextSpan{}
		if json.Unmarshal(value, &spans) != nil {
			continue
		}
		words = append(words, graphLiftedWords{key: key, spans: appendGraphRich([]graphTextSpan{}, spans), marked: true})
	}
	return words
}

// graphLiftedTextOf is what a block's content says of its words, by what its
// baseContent says the writer read of them. Two forms that each change them,
// to other words, are refused.
func graphLiftedTextOf(at string, content, base json.RawMessage) (graphLiftedText, error) {
	text := graphLiftedText{at: at, said: graphContentWords(content)}
	read := graphContentWords(base)
	if text.told = len(read) > 0; !text.told {
		return text, nil
	}
	text.read = read[0].spans
	for _, said := range text.said {
		// Compared in the form it was read in, or, given in that form alone,
		// by its words.
		before := read[0]
		for _, form := range read {
			if form.key == said.key {
				before = form
			}
		}
		if !before.marked || !said.marked {
			if composedText(graphRichString(before.spans)) == composedText(graphRichString(said.spans)) {
				continue
			}
			before.spans = graphPlainSpans(before.spans)
		} else if slices.Equal(before.spans, said.spans) {
			continue
		}
		if text.key != "" {
			if graphRichString(text.next) != graphRichString(said.spans) {
				return text, graphRefused(errorCodeGraphInvalid, "Check the paragraph content.",
					"%s.content.%s and content.%s give the block different words: give them once", at, text.key, said.key)
			}
			continue
		}
		text.key, text.read, text.next = said.key, before.spans, said.spans
	}
	return text, nil
}

// graphComposedSpans are spans with their words as the page keeps them
// (composed_text.go).
func graphComposedSpans(spans []graphTextSpan) []graphTextSpan {
	composed := slices.Clone(spans)
	for index := range composed {
		composed[index].Text = composedText(composed[index].Text)
	}
	return composed
}

func graphPlainSpans(spans []graphTextSpan) []graphTextSpan {
	if words := graphRichString(spans); words != "" {
		return []graphTextSpan{{Text: words}}
	}
	return []graphTextSpan{}
}

// graphTextEdit is a change of a block's words as they are stored: the runs
// taken, in UTF-16 units, first to last, and the spans put in at one place,
// counted before any is taken; or, for a text written whole, what changes in
// it, in turn (graph_text_in_place.go), and the spans written.
type graphTextEdit struct {
	blockID string
	taken   [][2]int
	at      int
	spans   []graphTextSpan
	changes []crdt.Delta
}

func (edit graphTextEdit) apply(transaction *crdt.Transaction, people map[string]crdt.Attributes) {
	text := transaction.GetText(ygoBlockTextRootPrefix + edit.blockID)
	if len(edit.changes) > 0 {
		text.ApplyDelta(transaction, edit.changes)
		return
	}
	at := edit.at
	for _, run := range slices.Backward(edit.taken) {
		text.Delete(transaction, run[0], run[1])
		if run[0] < edit.at {
			at -= min(run[1], edit.at-run[0])
		}
	}
	insertGraphTextSpansAt(transaction, text, at, edit.spans, people)
}

// graphStandingLetter is a letter of a block's text as it stands: the
// formatting it reads with, and where it is stored, in how many UTF-16 units:
// a closed mention's one mark stands for its whole name.
type graphStandingLetter struct {
	letter    rune
	marks     graphTextSpan
	at, units int
}

// graphStandingText is a block's text as it stands and its writer reads it:
// its spans, its letters, and its length as stored. Words suggested in and
// empty pieces aren't among its letters; an edit goes around them.
func graphStandingText(deltas []crdt.Delta, writer *graphTextWriter) (spans []graphTextSpan, letters []graphStandingLetter, end int) {
	for _, delta := range deltas {
		units := len(graphTextDeltaUnits(delta.Insert))
		for _, span := range graphTextSpansAsTheyStand(graphTextSpansFromDelta([]crdt.Delta{delta}), false) {
			if span.Text == "" {
				continue
			}
			kept := span.Text
			span.Text = writer.reads(span)
			spans = appendGraphRich(spans, []graphTextSpan{span})
			marks, at := span, end
			marks.Text = ""
			if span.Text != kept {
				mark, _ := utf8.DecodeRuneInString(span.Text)
				letters = append(letters, graphStandingLetter{letter: mark, marks: marks, at: at, units: len(utf16.Encode([]rune(kept)))})
				continue
			}
			for _, letter := range span.Text {
				letters = append(letters, graphStandingLetter{letter: letter, marks: marks, at: at, units: utf16.RuneLen(letter)})
				at += utf16.RuneLen(letter)
			}
		}
		end += units
	}
	return spans, letters, end
}

// graphLiftedTextOverWords settles the words a change's contents give blocks
// that have words in the page's document: the updates without them, and the
// edits that write them. It reads the document the change's own text goes into
// (applyContentGraphTextUpdates), as the change's writer reads it.
func graphLiftedTextOverWords(
	app core.App, writerID string, document *crdt.Doc, updates []graphTextUpdate, lifted map[string]graphLiftedText,
) ([]graphTextUpdate, []graphTextEdit, error) {
	if len(lifted) == 0 {
		return updates, nil, nil
	}
	settled, edits, closer := map[string]bool{}, []graphTextEdit{}, readerCloser(app, writerID)
	for _, blockID := range slices.SortedFunc(maps.Keys(lifted), func(left, right string) int { return cmp.Compare(lifted[left].at, lifted[right].at) }) {
		words := lifted[blockID]
		deltas := document.GetText(ygoBlockTextRootPrefix + blockID).ToDelta()
		if words.updated {
			var err error
			if updates, err = words.overTyped(deltas, updates, blockID); err != nil {
				return nil, nil, err
			}
			continue
		}
		if len(deltas) == 0 && (!words.told || graphRichString(words.read) == "") {
			continue
		}
		settled[blockID] = true
		edit, changes, err := words.over(deltas, newGraphTextWriter(app, closer))
		if err != nil {
			return nil, nil, err
		}
		if changes {
			edit.blockID = blockID
			edits = append(edits, edit)
		}
	}
	kept := make([]graphTextUpdate, 0, len(updates))
	for _, update := range updates {
		if !settled[update.BlockID] {
			kept = append(kept, update)
		}
	}
	return kept, edits, nil
}

// over is the edit that writes the words over the block's as they are stored.
func (text graphLiftedText) over(deltas []crdt.Delta, writer *graphTextWriter) (graphTextEdit, bool, error) {
	standing, letters, end := graphStandingText(deltas, writer)
	text.read, text.next, text.said = graphSpansInOneMark(text.read), graphSpansInOneMark(text.next), slices.Clone(text.said)
	for index := range text.said {
		text.said[index].spans = graphSpansInOneMark(text.said[index].spans)
	}
	// Told apart as the page keeps words, unless these were kept in parts.
	if words := graphRichString(standing); composedText(words) == words {
		text.read, text.next = graphComposedSpans(text.read), graphComposedSpans(text.next)
		for index := range text.said {
			text.said[index].spans = graphComposedSpans(text.said[index].spans)
		}
	}
	if !text.told {
		for _, said := range text.said {
			if said.marked && graphSpansRead(said.spans) != graphSpansRead(standing) || graphRichString(said.spans) != graphRichString(standing) {
				return graphTextEdit{}, false, graphConflictTold(errorCodeGraphTextTargetConflict, "The block already has other words.",
					"%s.content.%s would replace words you may not have read: give the content you read, its %s and its other fields, as %s.baseContent, "+
						"and what others wrote since stays", text.at, said.key, said.key, text.at)
			}
		}
		return graphTextEdit{}, false, nil
	}
	if text.key == "" {
		return graphTextEdit{}, false, nil
	}
	merged, err := mergeGraphRichText(text.read, text.next, standing)
	if err != nil {
		return graphTextEdit{}, false, graphConflictTold(errorCodeGraphRevisionConflict, "The block changed elsewhere. Try again.",
			"%s.baseContent.%s isn't what the block says where content.%s changes it: read the block again", text.at, text.key, text.key)
	}
	written := []graphStandingLetter{}
	for _, span := range merged {
		marks := span
		marks.Text = ""
		for _, letter := range span.Text {
			written = append(written, graphStandingLetter{letter: letter, marks: marks})
		}
	}
	same := func(left, right graphStandingLetter) bool {
		return left.letter == right.letter && left.marks == right.marks
	}
	start, tail := 0, 0
	for start < len(letters) && start < len(written) && same(letters[start], written[start]) {
		start++
	}
	for tail < len(letters)-start && tail < len(written)-start && same(letters[len(letters)-1-tail], written[len(written)-1-tail]) {
		tail++
	}
	if start == len(letters) && start == len(written) {
		return graphTextEdit{}, false, nil
	}
	from, to := start, len(letters)-tail
	put := cutGraphRich(merged, start, len(written)-tail)
	// A mention or an equation is one piece: words that change a part of one
	// take it whole, and what they leave of it is plain.
	piece := func(at int) bool {
		if at <= 0 || at >= len(letters) || letters[at-1].marks != letters[at].marks {
			return false
		}
		return letters[at].marks.Mention != "" || letters[at].marks.Equation != ""
	}
	before, after := "", ""
	for piece(from) || before != "" && from > 0 && letters[from-1].marks == letters[from].marks {
		from--
		before = string(letters[from].letter) + before
	}
	for piece(to) || after != "" && to < len(letters) && letters[to-1].marks == letters[to].marks {
		after += string(letters[to].letter)
		to++
	}
	put, err = writer.writes(appendGraphRich([]graphTextSpan{}, []graphTextSpan{{Text: before}}, put, []graphTextSpan{{Text: after}}))
	if err != nil {
		return graphTextEdit{}, false, err
	}
	edit := graphTextEdit{at: end, spans: put}
	if from < len(letters) {
		edit.at = letters[from].at
	} else if from > 0 {
		edit.at = letters[from-1].at + letters[from-1].units
	}
	for _, letter := range letters[from:to] {
		units, last := letter.units, len(edit.taken)-1
		if last >= 0 && edit.taken[last][0]+edit.taken[last][1] == letter.at {
			edit.taken[last][1] += units
			continue
		}
		edit.taken = append(edit.taken, [2]int{letter.at, units})
	}
	return edit, true, nil
}

// graphSpansRead is spans as a read of the page gives them, to tell words sent
// back as they were read.
func graphSpansRead(spans []graphTextSpan) string {
	values := make([]map[string]any, 0, len(spans))
	for _, span := range spans {
		if span.Text != "" {
			values = append(values, publicTextSpanValue(span))
		}
	}
	encoded, _ := json.Marshal(values)
	return string(encoded)
}

// graphConflictTold is a conflict with what to do about it.
func graphConflictTold(code, message, format string, args ...any) error {
	return &graphRequestError{status: http.StatusConflict, code: code, message: message, reason: fmt.Sprintf(format, args...)}
}
