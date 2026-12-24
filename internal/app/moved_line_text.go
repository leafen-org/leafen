package app

import (
	"cmp"
	"maps"
	"slices"
	"sort"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Which letter of a line is which once the line went to another page. A move
// copies a line's letters into the text of the page it goes to and takes them
// out of the one it left, so a letter is another there, while who types on in
// the page it left says where by the letters they see: after this one. Each
// line moved keeps the two side by side for a while, in memory: past that, or
// after the server started again, what comes late goes to the line's end.

const (
	movedLineTextKept = time.Hour
	// Two short lists a line; a move of more lines keeps those of its first.
	movedLineTextsMost = 10_000
)

// movedLineText is the letters a line took to page, as they were here and as
// they are there, in one order, and those that followed since after them.
type movedLineText struct {
	page     string
	from, to []crdt.TextSpan
	// taken is the letters of from, and went those of them it left with; told
	// is that they are known, as they are not of a line that left before the
	// server started.
	taken, went *crdt.IDSet
	told        bool
	at          time.Time
	movedLineSpot
	// lines are the lines made where it stood for what was typed in it since,
	// by writer (moved_line_words_left.go).
	lines map[string]string
	// there is the letter that is id there; false for one the line didn't take.
	there func(id crdt.ID) (crdt.ID, bool)
}

// movedLineSpot is where a line stood on the page it left: inside parentID,
// after afterID, each "" for none.
type movedLineSpot struct {
	stood             bool
	parentID, afterID string
}

func newMovedLineText(page string, from, to []crdt.TextSpan) *movedLineText {
	left := unknownMovedLineText(page).with(from, to)
	left.went, left.told = left.taken, true
	return left
}

// unknownMovedLineText is a line that went to page with letters nothing tells.
func unknownMovedLineText(page string) *movedLineText {
	left := movedLineText{page: page, went: crdt.NewIDSet(), at: time.Now()}
	return left.with(nil, nil)
}

func textSpanIDs(spans []crdt.TextSpan) *crdt.IDSet {
	ids := crdt.NewIDSet()
	for _, span := range spans {
		ids.Add(span.ID.Client, span.ID.Clock, uint64(span.Len))
	}
	// In order now, so that reading it changes nothing.
	for _, client := range ids.Clients() {
		ids.Ranges(client)
	}
	return ids
}

// with is the line's letters and those of from and to besides, here and there.
func (left *movedLineText) with(from, to []crdt.TextSpan) *movedLineText {
	next := *left
	next.from, next.to = slices.Concat(left.from, from), slices.Concat(left.to, to)
	next.taken = textSpanIDs(next.from)
	next.there = lettersBeside(next.from, next.to)
	return &next
}

// lettersBeside finds which letter of to is the one of from that is id: the two
// hold the same letters in one order.
func lettersBeside(from, to []crdt.TextSpan) func(crdt.ID) (crdt.ID, bool) {
	type stretch struct {
		span crdt.TextSpan
		at   int
	}
	laid := func(spans []crdt.TextSpan) []stretch {
		stretches, at := make([]stretch, len(spans)), 0
		for index, span := range spans {
			stretches[index] = stretch{span: span, at: at}
			at += span.Len
		}
		return stretches
	}
	beside := sync.OnceValues(func() ([]stretch, []stretch) {
		here := laid(from)
		slices.SortFunc(here, func(one, other stretch) int {
			return cmp.Or(cmp.Compare(one.span.ID.Client, other.span.ID.Client), cmp.Compare(one.span.ID.Clock, other.span.ID.Clock))
		})
		return here, laid(to)
	})
	return func(id crdt.ID) (crdt.ID, bool) {
		here, there := beside()
		index := sort.Search(len(here), func(index int) bool {
			first := here[index].span.ID
			return first.Client > id.Client || first.Client == id.Client && first.Clock > id.Clock
		}) - 1
		if index < 0 || here[index].span.ID.Client != id.Client || id.Clock-here[index].span.ID.Clock >= uint64(here[index].span.Len) {
			return crdt.ID{}, false
		}
		at := here[index].at + int(id.Clock-here[index].span.ID.Clock)
		index = sort.Search(len(there), func(index int) bool { return there[index].at > at }) - 1
		if index < 0 || at-there[index].at >= there[index].span.Len {
			return crdt.ID{}, false
		}
		letter := there[index].span.ID
		letter.Clock += uint64(at - there[index].at)
		return letter, true
	}
}

// takenAway is which of the line's letters an update deletes, nil for none. One
// that names every letter the line left with says what the server took out as
// the line went, heard back from a screen that has it.
func (left *movedLineText) takenAway(deletes *crdt.IDSet) *crdt.IDSet {
	if crdt.ExcludeIDSet(left.went, deletes).IsEmpty() {
		return nil
	}
	gone := crdt.IntersectIDSets(left.taken, deletes)
	if gone.IsEmpty() {
		return nil
	}
	return gone
}

type movedLineTextTable struct {
	mu    sync.Mutex
	pages map[string]map[string]*movedLineText
	count int
	// swept is when those past their time last went.
	swept time.Time
}

var movedLineTexts = movedLineTextTable{pages: map[string]map[string]*movedLineText{}}

func (table *movedLineTextTable) of(pageID, blockID string) *movedLineText {
	table.mu.Lock()
	defer table.mu.Unlock()
	return table.pages[pageID][blockID]
}

// linesMissing is the lines that left a page a while ago and took with them a
// letter one of the sets names.
func (table *movedLineTextTable) linesMissing(pageID string, deleted []*crdt.IDSet) []string {
	table.mu.Lock()
	defer table.mu.Unlock()
	missing := []string{}
	for blockID, left := range table.pages[pageID] {
		if slices.ContainsFunc(deleted, func(ids *crdt.IDSet) bool { return left.takenAway(ids) != nil }) {
			missing = append(missing, blockID)
		}
	}
	return missing
}

// leftAny is whether a line that left the page a while ago is kept.
func (table *movedLineTextTable) leftAny(pageID string) bool {
	table.mu.Lock()
	defer table.mu.Unlock()
	return len(table.pages[pageID]) > 0
}

// keepAtCommit keeps a line's letters once app's transaction is stored.
func (table *movedLineTextTable) keepAtCommit(app core.App, pageID, blockID string, left *movedLineText) {
	transaction := app.TxInfo()
	if transaction == nil {
		return
	}
	transaction.OnComplete(func(err error) error {
		if err == nil {
			table.keep(pageID, blockID, left)
		}
		return nil
	})
}

func (table *movedLineTextTable) keep(pageID, blockID string, left *movedLineText) {
	table.mu.Lock()
	defer table.mu.Unlock()
	if now := time.Now(); now.Sub(table.swept) > time.Minute {
		table.swept = now
		for page, lines := range table.pages {
			for block, line := range lines {
				if now.Sub(line.at) > movedLineTextKept {
					delete(lines, block)
					table.count--
				}
			}
			if len(lines) == 0 {
				delete(table.pages, page)
			}
		}
	}
	lines := table.pages[pageID]
	if lines[blockID] == nil {
		if table.count >= movedLineTextsMost {
			return
		}
		table.count++
	}
	if lines == nil {
		lines = map[string]*movedLineText{}
		table.pages[pageID] = lines
	}
	lines[blockID] = left
	// Back where it came from, its letters there are the line's own again.
	if back := table.pages[left.page]; back[blockID] != nil && back[blockID].page == pageID {
		delete(back, blockID)
		table.count--
	}
}

// lineOf is the line made for a writer where the line stood.
func (left *movedLineText) lineOf(actorID string) (string, bool) {
	if left == nil {
		return "", false
	}
	lineID, made := left.lines[actorID]
	return lineID, made
}

// madeLine keeps which line was made for a writer where line stood.
func (table *movedLineTextTable) madeLine(pageID string, line lineElsewhere, actorID, lineID string) {
	next := unknownMovedLineText(line.PageID)
	if left := table.of(pageID, line.ID); left != nil {
		*next = *left
	}
	next.lines = maps.Clone(next.lines)
	if next.lines == nil {
		next.lines = map[string]string{}
	}
	next.lines[actorID] = lineID
	table.keep(pageID, line.ID, next)
}

// letterThere is the letter that is id in the text of the page the line is on
// now: the line left as left says, and may have gone on from there.
func (left *movedLineText) letterThere(line lineElsewhere, id crdt.ID) (crdt.ID, bool) {
	for hops := 0; left != nil && hops < 8; hops++ {
		next, found := left.there(id)
		if !found || left.page == line.PageID {
			return next, found
		}
		left, id = movedLineTexts.of(left.page, line.ID), next
	}
	return crdt.ID{}, false
}

// straightTo is the line's letters here beside those on the page it is on now,
// where it went there by way of others.
func (left *movedLineText) straightTo(line lineElsewhere) *movedLineText {
	if left.page == line.PageID {
		return left
	}
	from, to := []crdt.TextSpan{}, []crdt.TextSpan{}
	for _, span := range left.from {
		for at := range span.Len {
			id := crdt.ID{Client: span.ID.Client, Clock: span.ID.Clock + uint64(at)}
			if there, found := left.letterThere(line, id); found {
				from, to = append(from, crdt.TextSpan{ID: id, Len: 1}), append(to, crdt.TextSpan{ID: there, Len: 1})
			}
		}
	}
	next := *left
	next.page, next.from, next.to = line.PageID, nil, nil
	return next.with(from, to)
}

// placesThere is, for each letter here, where in the line's text there what was
// typed after it goes: the start for what was typed before the first (nil), the
// end where that can't be told.
func (left *movedLineText) placesThere(line lineElsewhere, text *crdt.YText, after []*crdt.ID) []int {
	places, letters, of := make([]int, len(after)), []crdt.ID{}, []int{}
	for index, id := range after {
		places[index] = text.Len()
		if id == nil {
			if left.told {
				places[index] = 0
			}
			continue
		}
		if letter, found := left.letterThere(line, *id); found {
			letters, of = append(letters, letter), append(of, index)
		}
	}
	for index, place := range crdt.TextIndexesAfter(text, letters) {
		if place >= 0 {
			places[of[index]] = place
		}
	}
	return places
}

// idsThere is the letters there that are ids here.
func (left *movedLineText) idsThere(line lineElsewhere, ids *crdt.IDSet) *crdt.IDSet {
	there := crdt.NewIDSet()
	for _, client := range ids.Clients() {
		for _, run := range ids.Ranges(client) {
			for clock := run.Clock; clock < run.Clock+run.Len; clock++ {
				if id, found := left.letterThere(line, crdt.ID{Client: client, Clock: clock}); found {
					there.Add(id.Client, id.Clock, 1)
				}
			}
		}
	}
	return there
}
