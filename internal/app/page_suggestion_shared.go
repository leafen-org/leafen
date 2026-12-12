package app

import (
	"slices"
	"strings"

	"github.com/reearth/ygo/crdt"
)

// A replacement typed over words someone else's open suggestion already
// suggests away shares them: a second person's words typed over the
// first's struck ones read "바꾸기: “〈the struck words〉”" on its card as
// on the first's; accepting the second and rejecting the first leaves the
// second's words alone. The words stay the first suggestion's (suggestionId) and are
// the others' too (suggestionAlso: their ids, space-separated, in the order
// they came). Any of them accepted takes the words away; one rejected leaves
// them to the rest, the first's handing them to the one after it. Before,
// the second suggested only its new words, and accepting it and rejecting
// the first left the old words beside them. Accepting both still leaves
// both new words. A block's text and a simple table's
// cell, kept as spans (page_suggestion_cells.go), keep the share alike: a
// span carries it as its suggestionAlso, so text written again from its
// spans (a cell's, a copy, a move) keeps it, and a cell's replacement over
// another's struck words shares them as a block's does.

const textSuggestionAlso = "suggestionAlso"

// sharers are the other open suggestions that suggest a run's words away
// besides its own; none for a run that isn't suggested away.
func (run suggestionTextRun) sharers() []string {
	kind, id := run.suggestion()
	also, _ := run.Attributes[textSuggestionAlso].(string)
	if kind != textSuggestionDelete || id == "" || also == "" {
		return nil
	}
	return strings.Fields(also)
}

// suggestionIDsOf are the suggestions a run's words are in: its own and
// those that share them.
func (run suggestionTextRun) suggestionIDsOf() []string {
	_, id := run.suggestion()
	if id == "" {
		return nil
	}
	return append([]string{id}, run.sharers()...)
}

func suggestionAlsoValue(ids []string) any {
	if len(ids) == 0 {
		return nil
	}
	return strings.Join(ids, " ")
}

// shareSuggestedAway makes words another suggestion suggests away a new
// replacement's too.
func shareSuggestedAway(transaction *crdt.Transaction, text *crdt.YText, run suggestionTextRun, from, to int, id string) {
	sharers := run.sharers()
	if slices.Contains(sharers, id) {
		return
	}
	text.Format(transaction, from, to-from, crdt.Attributes{textSuggestionAlso: suggestionAlsoValue(append(sharers, id))})
}

// settleSharedSuggestedAway settles a suggestion's share of a run another
// suggestion suggests away, or hands its own such run to the next that
// shares it when rejected; whether the run was settled so.
func settleSharedSuggestedAway(
	transaction *crdt.Transaction, text *crdt.YText, run suggestionTextRun, suggestionID string, accept bool,
) bool {
	sharers := run.sharers()
	if len(sharers) == 0 {
		return false
	}
	_, id := run.suggestion()
	length := run.End - run.Start
	switch {
	case id == suggestionID && accept:
		return false
	case id == suggestionID:
		text.Format(transaction, run.Start, length, crdt.Attributes{
			"suggestionId": sharers[0], textSuggestionAlso: suggestionAlsoValue(sharers[1:]),
		})
	case !slices.Contains(sharers, suggestionID):
		return false
	case accept:
		text.Delete(transaction, run.Start, length)
	default:
		text.Format(transaction, run.Start, length, crdt.Attributes{
			textSuggestionAlso: suggestionAlsoValue(slices.DeleteFunc(slices.Clone(sharers), func(other string) bool { return other == suggestionID })),
		})
	}
	return true
}
