package app

import (
	"slices"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/reearth/ygo/crdt"
)

// One character typed over a simple table cell's words while suggesting
// keeps the first of those words' characters that is the same: "o" over
// "echo foxtrot" strikes "ech" and " foxtrot" and
// leaves the "o" between them standing, the card "삭제: “ech foxtrot”"; "r"
// over "bravo" strikes "b" and "avo"; "l" over "hotel" strikes "hote". It is
// a replacement still, the caret just after its last struck character: the
// characters typed next go in there as its new words, one card ("ech̶o
// foxtrot̶mega", "바꾸기: “ech foxtrot”"; "hote̶imal", "바꾸기: “hote”" — "ima"
// before the kept "l", typed at once or a while after). A character the
// words don't hold strikes them whole, the new one after them
// (suggestReplace), and pasted words always do, one character too ("milk"
// over "kilo", "indiana" over "india", "jul" over "juliet", "a" over
// "bravo"): the screen says a paste is one (suggestionCreateInput.Pasted),
// and an agent's edit (notion-create-suggested-edit) is typed. A block's
// text keeps none ("o" over a paragraph's "echo foxtrot" reads "o" then
// struck "echo foxtrot").

// suggestionKeptCharacter is the UTF-16 place of the first standing
// character in a range that is the one character typed over it.
func suggestionKeptCharacter(runs []suggestionTextRun, start, end int, content string) (int, int, bool) {
	if utf8.RuneCountInString(content) != 1 {
		return 0, 0, false
	}
	for _, run := range runs {
		if kind, id := run.suggestion(); kind != "" || id != "" || run.End <= start || run.Start >= end {
			continue
		}
		at := run.Start
		for _, character := range run.Text {
			size := max(utf16.RuneLen(character), 1)
			if at >= start && at+size <= end && string(character) == content {
				return at, at + size, true
			}
			at += size
		}
	}
	return 0, 0, false
}

// suggestKeptReplace suggests a cell's range away round the character kept
// in it: its other standing words struck, the author's own suggested words
// in it removed, words anyone else suggests away shared, nothing put in —
// a replacement whose new words are still to come (cellReplacementGoingOn).
func suggestKeptReplace(
	transaction *crdt.Transaction, text *crdt.YText, runs []suggestionTextRun,
	start, end, keptStart, keptEnd int, newID string, own suggestionOwner,
) suggestionEdit {
	edit := suggestionEdit{SuggestionID: newID, Kind: textSuggestionReplace, Revised: []string{}}
	// From the end, and in a run its part after the kept character first, so what comes before keeps its offsets.
	for index := len(runs) - 1; index >= 0; index-- {
		run := runs[index]
		for _, part := range [][2]int{{max(run.Start, start, keptEnd), min(run.End, end)}, {max(run.Start, start), min(run.End, end, keptStart)}} {
			from, to := part[0], part[1]
			if from >= to {
				continue
			}
			switch kind, id := run.suggestion(); {
			case kind == "" && id == "":
				text.Format(transaction, from, to-from, crdt.Attributes{"suggestion": textSuggestionDelete, "suggestionId": newID})
				edit.Changed = true
			case kind == textSuggestionDelete && id != "" && !own(id, textSuggestionDelete) && !own(id, textSuggestionReplace):
				shareSuggestedAway(transaction, text, run, from, to, newID)
				edit.Changed = true
			case kind == textSuggestionInsert && own(id, kind):
				text.Delete(transaction, from, to-from)
				if !slices.Contains(edit.Revised, id) {
					edit.Revised = append(edit.Revised, id)
				}
			}
		}
	}
	return edit
}

// cellReplacementGoingOn is the suggestion a cell's replacement whose new
// words are still to come (suggestKeptReplace) is, where an insert at an
// offset goes on with it: at the end of its last words struck, the caret's
// place. "" for none; whose it is, the insert checks (suggestInsert).
func cellReplacementGoingOn(runs []suggestionTextRun, offset int) string {
	for index, run := range runs {
		kind, id := run.suggestion()
		if kind != textSuggestionDelete || id == "" || run.End != offset {
			continue
		}
		// Its last words struck, and no new words yet.
		if slices.ContainsFunc(runs[index+1:], func(later suggestionTextRun) bool { _, laterID := later.suggestion(); return laterID == id }) ||
			slices.ContainsFunc(runs, func(other suggestionTextRun) bool {
				otherKind, otherID := other.suggestion()
				return otherKind == textSuggestionInsert && otherID == id
			}) {
			return ""
		}
		return id
	}
	return ""
}
