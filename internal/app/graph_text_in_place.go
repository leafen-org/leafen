package app

import (
	"encoding/json"
	"reflect"
	"slices"
	"unicode"
	"unicode/utf16"

	"github.com/reearth/ygo/crdt"
)

// A write that gives a block's whole text over the text it has — page
// Markdown an agent or an integration changed a word of, the public API's
// block update, a history's revert — changes only the letters it changes:
// the words that stay are the very letters they were, so what someone types
// in the paragraph at that moment stays where they type it, their caret
// follows it, and their ⌘Z finds it. Before, the text was taken away whole
// and written again, and the letters typed beside an agent's edits of the
// first word went to the paragraph's start, out of order (2026-12-30).
//
// The text the write leaves is the one writing it whole would: made on a
// text of its own first, marks, pieces, kept people and open suggestions
// with it, then told apart from the one the block holds.

// inPlace is what makes a block's text the one the update writes, as it is
// after the change: false when it is that already.
func (kept graphTextKeptSuggestions) inPlace(
	standing []crdt.Delta, update graphTextUpdate, people map[string]crdt.Attributes,
) (graphTextEdit, bool) {
	written := crdt.New()
	text := written.GetText(update.BlockID)
	written.Transact(func(transaction *crdt.Transaction) {
		kept.insert(transaction, text, update, people)
	})
	changes := graphTextChanges(standing, text.ToDelta())
	return graphTextEdit{blockID: update.BlockID, changes: changes, spans: update.Spans}, len(changes) > 0
}

// graphTextUnits is a text as its UTF-16 units, each with the run it is in;
// plain says which runs are words that stand, no mention, equation, embed or
// words suggested in.
type graphTextUnits struct {
	runs  []crdt.Delta
	plain []bool
	units []uint16
	run   []int32
}

func graphTextUnitsOf(deltas []crdt.Delta) graphTextUnits {
	text := graphTextUnits{runs: deltas}
	for index, delta := range deltas {
		_, isText := delta.Insert.(string)
		text.plain = append(text.plain, isText && !graphTextAtomic(delta.Attributes) && delta.Attributes["suggestion"] != textSuggestionInsert)
		units := graphTextDeltaUnits(delta.Insert)
		text.units = append(text.units, units...)
		for range units {
			text.run = append(text.run, int32(index))
		}
	}
	return text
}

// graphTextWord is a part of a text that stays or goes as one: a word, a
// letter of a script that writes no spaces, a space or a mark, or a mention,
// an equation or an embed whole.
type graphTextWord struct {
	from, to int
	// within is the suggestion a run is suggested in by, "" for one that stands.
	within string
	// whole is a mention, an equation or an embed; blank a space or a mark.
	whole, blank bool
}

// words are the text's between two units, and the key each is told apart by.
// Marks aren't in it but for a whole one's: a word whose marks alone change
// stays.
func (text graphTextUnits) words(from, to int) ([]graphTextWord, []string) {
	words, keys := []graphTextWord{}, []string{}
	within := func(attributes crdt.Attributes) string {
		if kind, _ := attributes["suggestion"].(string); kind != textSuggestionInsert {
			return ""
		}
		id, _ := attributes["suggestionId"].(string)
		return textSuggestionInsert + id
	}
	for at := from; at < to; {
		run := text.runs[text.run[at]]
		word := graphTextWord{from: at, within: within(run.Attributes)}
		_, isText := run.Insert.(string)
		if !isText || graphTextAtomic(run.Attributes) {
			for at < to && text.run[at] == text.run[word.from] {
				at++
			}
			word.to, word.whole = at, true
			insert, _ := json.Marshal(run.Insert)
			marks, _ := json.Marshal(graphTextSetAttributes(run.Attributes))
			words, keys = append(words, word), append(keys, "\x00"+string(insert)+string(marks))
			continue
		}
		last, size := text.letter(at)
		word.blank = !unicode.IsLetter(last) && !unicode.IsNumber(last)
		for at += size; at < to; at += size {
			if text.run[at] != text.run[at-1] {
				next := text.runs[text.run[at]]
				if _, isText := next.Insert.(string); !isText || graphTextAtomic(next.Attributes) || within(next.Attributes) != word.within {
					break
				}
			}
			var letter rune
			if letter, size = text.letter(at); !graphRichSameWord(last, letter) && !graphTextLetterGoesOn(last, letter) {
				break
			}
			last = letter
		}
		word.to = at
		words = append(words, word)
		keys = append(keys, word.within+"\x00"+string(utf16.Decode(text.units[word.from:word.to])))
	}
	return words, keys
}

// letter is the one at a unit of plain words, and the units it takes.
func (text graphTextUnits) letter(at int) (rune, int) {
	if at+1 < len(text.units) {
		if letter := utf16.DecodeRune(rune(text.units[at]), rune(text.units[at+1])); letter != unicode.ReplacementChar {
			return letter, 2
		}
	}
	return rune(text.units[at]), 1
}

// graphTextLetterGoesOn tells whether a letter is written on the one before:
// an accent, an emoji's skin or its joined half.
func graphTextLetterGoesOn(last, letter rune) bool {
	const joiner = '\u200d'
	return unicode.IsMark(letter) || letter == joiner || last == joiner || letter >= 0x1F3FB && letter <= 0x1F3FF
}

// graphTextSetAttributes are a run's marks that are set.
func graphTextSetAttributes(attributes crdt.Attributes) crdt.Attributes {
	set := make(crdt.Attributes, len(attributes))
	for key, value := range attributes {
		if value != nil {
			set[key] = value
		}
	}
	return set
}

// graphTextChanges is what makes one text the other, in turn from its start:
// the words that stay passed over, given the marks that change on them, and
// between them the words put in and the words taken. Those put in go before
// those taken, so letters typed at the end of a word meanwhile stay after it.
func graphTextChanges(standing, wanted []crdt.Delta) []crdt.Delta {
	changes := graphTextChangeList{before: graphTextUnitsOf(standing), after: graphTextUnitsOf(wanted)}
	end, nextEnd := len(changes.before.units), len(changes.after.units)
	// Of a long text a change is most often a word: the rest isn't gone through word by word.
	head, tail := changes.alike(0, end, 0, nextEnd)
	for head > 0 && changes.before.units[head-1] != ' ' {
		head--
	}
	for tail > 0 && changes.before.units[end-tail] != ' ' {
		tail--
	}
	words, keys := changes.before.words(head, end-tail)
	next, nextKeys := changes.after.words(head, nextEnd-tail)
	stays, _ := lineMatches(keys, nextKeys)
	graphTextDropLoneBlanks(words, stays)
	changes.stay(0, 0, head)
	from, to := head, head
	for index, word := range words {
		if stays[index] >= 0 {
			kept := next[stays[index]]
			changes.stretch(from, word.from, to, kept.from)
			changes.stay(word.from, kept.from, word.to-word.from)
			from, to = word.to, kept.to
		}
	}
	changes.stretch(from, end-tail, to, nextEnd-tail)
	changes.stay(end-tail, nextEnd-tail, tail)
	return changes.list
}

// graphTextDropLoneBlanks leaves out spaces and marks that alone would stay
// between words that change: a sentence written anew is one change, not one
// for each of its words.
func graphTextDropLoneBlanks(words []graphTextWord, stays []int) {
	for start := 0; start < len(words); {
		if stays[start] < 0 {
			start++
			continue
		}
		end, blank := start, true
		for ; end < len(words) && stays[end] >= 0 && (end == start || stays[end] == stays[end-1]+1); end++ {
			blank = blank && words[end].blank && !words[end].whole
		}
		if blank && start > 0 && end < len(words) {
			for index := start; index < end; index++ {
				stays[index] = -1
			}
		}
		start = end
	}
}

// graphTextChangeList gathers what makes the text before the one after. What
// passes over the words left at the end isn't said.
type graphTextChangeList struct {
	before, after graphTextUnits
	list          []crdt.Delta
	passed        int
}

func (changes *graphTextChangeList) say(change crdt.Delta) {
	if changes.passed > 0 {
		changes.list = append(changes.list, crdt.Delta{Op: crdt.DeltaOpRetain, Retain: changes.passed})
		changes.passed = 0
	}
	changes.list = append(changes.list, change)
}

// stay passes over words that stay, giving them the marks they have after
// where those differ.
func (changes *graphTextChangeList) stay(from, to, length int) {
	for at := 0; at < length; {
		end, was, is := at, changes.before.run[from+at], changes.after.run[to+at]
		for end < length && changes.before.run[from+end] == was && changes.after.run[to+end] == is {
			end++
		}
		if marks := graphTextChangedMarks(changes.before.runs[was].Attributes, changes.after.runs[is].Attributes); len(marks) > 0 {
			changes.say(crdt.Delta{Op: crdt.DeltaOpRetain, Retain: end - at, Attributes: marks})
		} else {
			changes.passed += end - at
		}
		at = end
	}
}

// alike is how many units a stretch of each text begins and ends with alike,
// of words that stand; a letter written in two units is alike whole.
func (changes *graphTextChangeList) alike(from, end, to, nextEnd int) (head, tail int) {
	before, after, most := changes.before, changes.after, min(end-from, nextEnd-to)
	same := func(at, next int) bool {
		return before.units[at] == after.units[next] && before.plain[before.run[at]] && after.plain[after.run[next]]
	}
	for head < most && same(from+head, to+head) {
		head++
	}
	for tail < most-head && same(end-1-tail, nextEnd-1-tail) {
		tail++
	}
	if head > 0 && before.units[from+head-1]&0xFC00 == 0xD800 {
		head--
	}
	if tail > 0 && before.units[end-tail]&0xFC00 == 0xDC00 {
		tail--
	}
	return head, tail
}

// stretch changes a stretch of words into another's, the letters both begin
// and end with staying: a word given another ending keeps the ones before it.
func (changes *graphTextChangeList) stretch(from, end, to, nextEnd int) {
	head, tail := changes.alike(from, end, to, nextEnd)
	changes.stay(from, to, head)
	for _, run := range changes.after.cut(to+head, nextEnd-tail) {
		changes.say(run)
	}
	if taken := end - from - head - tail; taken > 0 {
		changes.say(crdt.Delta{Op: crdt.DeltaOpDelete, Delete: taken})
	}
	changes.stay(end-tail, nextEnd-tail, tail)
}

// cut is the text's runs between two units.
func (text graphTextUnits) cut(from, to int) []crdt.Delta {
	runs := []crdt.Delta{}
	for at := from; at < to; {
		end := at
		for end < to && text.run[end] == text.run[at] {
			end++
		}
		run := text.runs[text.run[at]]
		if _, isText := run.Insert.(string); isText {
			run.Insert = string(utf16.Decode(text.units[at:end]))
		}
		runs, at = append(runs, run), end
	}
	return runs
}

// graphTextChangedMarks are the marks that make one run's another's, one
// taken off named nil.
func graphTextChangedMarks(before, after crdt.Attributes) crdt.Attributes {
	marks := crdt.Attributes{}
	for key, value := range after {
		if !reflect.DeepEqual(before[key], value) {
			marks[key] = value
		}
	}
	for key, value := range before {
		if _, stays := after[key]; !stays && value != nil {
			marks[key] = nil
		}
	}
	return marks
}

// overTyped is a change's updates, the one that gives this block its whole
// text keeping what others wrote in the block since its writer read it:
// letters stored between a write's read of the page and its own store were
// taken away with the text it wrote over (2026-12-30: of 300 letters typed
// beside an agent's edits of the first word, some 14). Where both changed the
// same words it is a conflict, and the write is planned again on the text as
// it is now (replacePageMarkdown).
func (text graphLiftedText) overTyped(standing []crdt.Delta, updates []graphTextUpdate, blockID string) ([]graphTextUpdate, error) {
	now := appendGraphRich([]graphTextSpan{}, graphTextSpansAsTheyStand(graphTextSpansFromDelta(standing), false))
	read := appendGraphRich([]graphTextSpan{}, text.read)
	at := slices.IndexFunc(updates, func(update graphTextUpdate) bool { return update.BlockID == blockID })
	if at < 0 || slices.Equal(read, now) {
		return updates, nil
	}
	merged, err := mergeGraphRichText(read, graphComposedSpans(updates[at].Spans), now)
	// An empty piece among the words has no place in what others wrote.
	if err != nil || slices.ContainsFunc(updates[at].Spans, graphTextEmptyPieceSpan) {
		return nil, graphConflictTold(errorCodeGraphRevisionConflict, "The block changed elsewhere. Try again.",
			"block %s changed where this change writes it: read the page again", blockID)
	}
	updates = slices.Clone(updates)
	updates[at].Spans = merged
	return updates, nil
}

// textsRead are the texts, as they were read, of the blocks a write of the
// page's Markdown changes (overTyped).
func (projection notionPageMarkdownProjection) textsRead(operations []graphOperation) map[string]graphLiftedText {
	read := map[string]graphLiftedText{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		if _, there := projection.BlockTypes[operation.Block.ID]; there {
			read[operation.Block.ID] = graphLiftedText{read: projection.texts[operation.Block.ID], updated: true}
		}
	}
	return read
}
