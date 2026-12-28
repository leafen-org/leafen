package app

import (
	"encoding/json"
	"reflect"
	"slices"
	"unicode/utf16"

	"github.com/reearth/ygo/crdt"
)

// Taking back an accepted or rejected suggestion puts its words back into the
// text as it reads now, which others may have written in since: the words the
// settling took away come back after the letter that was before them, or the
// nearest before that still there; the letters it left take back the marks it
// took, or lose those it gave; and what others wrote or took away since stays
// written or taken away. The letters settling left are found in the text now
// by reading the two side by side (suggestionLettersIn).

// suggestionSettling is a suggestion accepted or rejected.
type suggestionSettling struct {
	id     string
	accept bool
}

// suggestionPastLetter is a letter, or an embed, of the text a suggestion was
// settled in: its marks before that and after it.
type suggestionPastLetter struct {
	suggestionLetter
	after crdt.Attributes
	// gone is whether settling took it away, and turn whether it is no letter
	// but where the second of two joined blocks starts.
	gone, turn bool
}

// suggestionLetter is a letter or an embed of a text and its marks, found by
// what it reads as, as long in the text as length.
type suggestionLetter struct {
	reads  string
	insert any
	length int
	marks  crdt.Attributes
}

// suggestionPastLimit is the most letters written and taken away in one
// block's middle since it was settled that its letters are still found
// between.
const suggestionPastLimit = 2000

func suggestionLetters(text []crdt.Delta) []suggestionLetter {
	letters := []suggestionLetter{}
	for _, item := range text {
		if item.Op != crdt.DeltaOpInsert || item.Insert == nil {
			continue
		}
		content, isText := item.Insert.(string)
		if !isText {
			encoded, _ := json.Marshal(item.Insert)
			letters = append(letters, suggestionLetter{reads: "\x00" + string(encoded), insert: item.Insert, length: 1, marks: item.Attributes})
			continue
		}
		for _, letter := range content {
			letters = append(letters, suggestionLetter{
				reads: string(letter), insert: string(letter), length: max(utf16.RuneLen(letter), 1), marks: item.Attributes,
			})
		}
	}
	return letters
}

// settledSuggestionMarks are a piece of text's marks once suggestions are
// settled on it, in turn, and whether it is still there then.
func settledSuggestionMarks(piece crdt.Delta, settled ...suggestionSettling) (crdt.Attributes, bool) {
	held := suggestionTextRun{Attributes: piece.Attributes}.suggestionIDsOf()
	if !slices.ContainsFunc(settled, func(one suggestionSettling) bool { return slices.Contains(held, one.id) }) {
		return piece.Attributes, true
	}
	document := crdt.New()
	const root = "piece"
	document.Transact(func(transaction *crdt.Transaction) {
		transaction.GetText(root).ApplyDelta(transaction, []crdt.Delta{{Op: crdt.DeltaOpInsert, Insert: piece.Insert, Attributes: piece.Attributes}})
	})
	for _, one := range settled {
		runs := suggestionTextRuns(document.GetText(root))
		document.Transact(func(transaction *crdt.Transaction) {
			settleSuggestion(transaction, transaction.GetText(root), runs, one.id, one.accept)
		})
	}
	left := document.GetText(root).ToDelta()
	if len(left) == 0 {
		return nil, false
	}
	return left[0].Attributes, true
}

// suggestionPastLetters are the letters of a text before a suggestion in it
// was settled. The others settled since then (since) are settled on them
// first, so a word that went with one of those too doesn't come back.
func suggestionPastLetters(text []crdt.Delta, settled suggestionSettling, since []suggestionSettling) []suggestionPastLetter {
	letters := []suggestionPastLetter{}
	for _, piece := range text {
		before, there := settledSuggestionMarks(piece, since...)
		if !there {
			continue
		}
		piece.Attributes = before
		after, stayed := settledSuggestionMarks(piece, settled)
		for _, letter := range suggestionLetters([]crdt.Delta{piece}) {
			letters = append(letters, suggestionPastLetter{suggestionLetter: letter, after: after, gone: !stayed})
		}
	}
	return letters
}

// suggestionPieceBack is a piece of a text as taking a suggestion's settling
// back leaves it: one it holds now (kept), with the marks that change, or one
// that comes back.
type suggestionPieceBack struct {
	suggestionLetter
	kept    bool
	changes crdt.Attributes
	turn    bool
}

// suggestionWordsBack is a text as taking a suggestion's settling back leaves
// it, from the text now and the letters before that.
func suggestionWordsBack(now []crdt.Delta, past []suggestionPastLetter) ([]suggestionPieceBack, error) {
	letters := suggestionLetters(now)
	stayed := make([]string, 0, len(past))
	for _, letter := range past {
		if !letter.gone && !letter.turn {
			stayed = append(stayed, letter.reads)
		}
	}
	reads := make([]string, len(letters))
	for index, letter := range letters {
		reads[index] = letter.reads
	}
	found, ok := suggestionLettersIn(stayed, reads)
	if !ok {
		return nil, errSuggestionDecisionStays
	}
	pieces := make([]suggestionPieceBack, 0, len(letters)+len(past))
	at, read := 0, 0
	keepTo := func(end int) {
		for ; at < end; at++ {
			pieces = append(pieces, suggestionPieceBack{suggestionLetter: letters[at], kept: true})
		}
	}
	for _, letter := range past {
		if letter.gone || letter.turn {
			pieces = append(pieces, suggestionPieceBack{suggestionLetter: letter.suggestionLetter, turn: letter.turn})
			continue
		}
		place := found[read]
		read++
		if place < 0 {
			continue
		}
		keepTo(place)
		changes, err := suggestionMarksBack(letter, letters[place].marks)
		if err != nil {
			return nil, err
		}
		piece := suggestionPieceBack{suggestionLetter: letters[place], kept: true, changes: changes}
		if changes != nil {
			piece.marks = crdt.Attributes{}
			for mark, value := range letters[place].marks {
				piece.marks[mark] = value
			}
			for mark, value := range changes {
				if piece.marks[mark] = value; value == nil {
					delete(piece.marks, mark)
				}
			}
		}
		pieces = append(pieces, piece)
		at = place + 1
	}
	keepTo(len(letters))
	return pieces, nil
}

// suggestionOwnMarks are the marks that say which suggestion a letter is in.
var suggestionOwnMarks = []string{"suggestion", "suggestionId", "suggestionBefore", textSuggestionAlso}

// suggestionMarksBack are the marks a letter that stayed (now its marks as
// they are) changes to as its suggestion's settling is taken back. A mark
// someone changed since stays theirs. A letter someone has suggested a change
// to since can't be in both suggestions, so nothing is taken back.
func suggestionMarksBack(letter suggestionPastLetter, now crdt.Attributes) (crdt.Attributes, error) {
	same := func(left, right crdt.Attributes, mark string) bool {
		return sameSuggestionMark(left[mark], right[mark])
	}
	changes := crdt.Attributes{}
	if slices.ContainsFunc(suggestionOwnMarks, func(mark string) bool { return !same(letter.marks, letter.after, mark) }) {
		if slices.ContainsFunc(suggestionOwnMarks, func(mark string) bool { return !same(letter.after, now, mark) }) {
			return nil, errSuggestionDecisionStays
		}
		for _, mark := range suggestionOwnMarks {
			if !same(letter.marks, now, mark) {
				changes[mark] = letter.marks[mark]
			}
		}
	}
	for _, marks := range []crdt.Attributes{letter.marks, letter.after} {
		for mark := range marks {
			if !slices.Contains(suggestionOwnMarks, mark) && !same(letter.marks, letter.after, mark) && same(letter.after, now, mark) {
				changes[mark] = letter.marks[mark]
			}
		}
	}
	if len(changes) == 0 {
		return nil, nil
	}
	return changes, nil
}

// sameSuggestionMark compares two values of a mark, one kept as JSON.
func sameSuggestionMark(left, right any) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	if reflect.DeepEqual(left, right) {
		return true
	}
	first, firstErr := json.Marshal(left)
	second, secondErr := json.Marshal(right)
	return firstErr == nil && secondErr == nil && string(first) == string(second)
}

// suggestionPiecesChange is the change that makes a text its pieces, those it
// holds now staying where they are, and takes away what goes to another block
// from before them and after them, as long as it is.
func suggestionPiecesChange(pieces []suggestionPieceBack, awayBefore, awayAfter int) []crdt.Delta {
	change := []crdt.Delta{}
	if awayBefore > 0 {
		change = append(change, crdt.Delta{Op: crdt.DeltaOpDelete, Delete: awayBefore})
	}
	for _, piece := range pieces {
		var last *crdt.Delta
		if len(change) > 0 {
			last = &change[len(change)-1]
		}
		if piece.kept {
			if last != nil && last.Op == crdt.DeltaOpRetain && reflect.DeepEqual(last.Attributes, piece.changes) {
				last.Retain += piece.length
				continue
			}
			change = append(change, crdt.Delta{Op: crdt.DeltaOpRetain, Retain: piece.length, Attributes: piece.changes})
			continue
		}
		change = appendSuggestionPiece(change, piece)
	}
	if awayAfter > 0 {
		change = append(change, crdt.Delta{Op: crdt.DeltaOpDelete, Delete: awayAfter})
	}
	return change
}

// suggestionPiecesText is a text of pieces, written where there is none.
func suggestionPiecesText(pieces []suggestionPieceBack) []crdt.Delta {
	text := []crdt.Delta{}
	for _, piece := range pieces {
		text = appendSuggestionPiece(text, piece)
	}
	return text
}

func appendSuggestionPiece(text []crdt.Delta, piece suggestionPieceBack) []crdt.Delta {
	if letter, isText := piece.insert.(string); isText && len(text) > 0 {
		last := &text[len(text)-1]
		if words, goesOn := last.Insert.(string); goesOn && last.Op == crdt.DeltaOpInsert && reflect.DeepEqual(last.Attributes, piece.marks) {
			last.Insert = words + letter
			return text
		}
	}
	return append(text, crdt.Delta{Op: crdt.DeltaOpInsert, Insert: piece.insert, Attributes: piece.marks})
}

// suggestionLettersHeld is how many letters of a text of pieces a suggestion
// holds.
func suggestionLettersHeld(pieces []suggestionPieceBack, id string) int {
	held := 0
	for _, piece := range pieces {
		if slices.Contains(suggestionTextRun{Attributes: piece.marks}.suggestionIDsOf(), id) {
			held++
		}
	}
	return held
}

func suggestionPiecesKept(pieces []suggestionPieceBack) int {
	length := 0
	for _, piece := range pieces {
		if piece.kept {
			length += piece.length
		}
	}
	return length
}

// suggestionLettersIn finds the letters of a text in the text it became: for
// each its place there, -1 for one no longer there. It answers false where
// more was written and taken away between them than suggestionPastLimit.
func suggestionLettersIn(before, now []string) ([]int, bool) {
	found := make([]int, len(before))
	for index := range found {
		found[index] = -1
	}
	start := 0
	for start < len(before) && start < len(now) && before[start] == now[start] {
		found[start] = start
		start++
	}
	left, right := len(before), len(now)
	for left > start && right > start && before[left-1] == now[right-1] {
		left--
		right--
		found[left] = right
	}
	a, b := before[start:left], now[start:right]
	if len(a) == 0 || len(b) == 0 {
		return found, true
	}
	// The shortest way from one to the other (Myers): for each number of
	// letters written or taken away, how far each way of doing so reaches.
	reach := [][]int32{}
	for steps := 0; steps <= min(len(a)+len(b), suggestionPastLimit); steps++ {
		next := make([]int32, steps+1)
		for way := range next {
			x := 0
			if steps > 0 {
				x, _ = suggestionLettersStep(reach[steps-1], way, steps)
			}
			for y := x - (2*way - steps); x < len(a) && y < len(b) && a[x] == b[y]; y++ {
				x++
			}
			next[way] = int32(x)
			if x < len(a) || x-(2*way-steps) < len(b) {
				continue
			}
			// The end: back along the way, each letter the two share.
			for ; steps >= 0; steps-- {
				from, written := 0, false
				if steps > 0 {
					from, written = suggestionLettersStep(reach[steps-1], way, steps)
				}
				for ; x > from; x-- {
					found[start+x-1] = start + x - 1 - (2*way - steps)
				}
				if !written {
					x, way = from-1, way-1
				}
			}
			return found, true
		}
		reach = append(reach, next)
	}
	return nil, false
}

// suggestionLettersStep is where a way goes on from the steps before it: past
// a letter written since (true), or past one taken away.
func suggestionLettersStep(before []int32, way, steps int) (int, bool) {
	if way == 0 || way != steps && before[way-1] < before[way] {
		return int(before[way]), true
	}
	return int(before[way-1]) + 1, false
}
