package app

import "encoding/json"

// What a revert takes back is known by what the reverted versions left, not
// by who changed it last: a block, a field or a value goes back while it
// reads as they left it, and stays, named, once it reads otherwise. Undone
// once and brought back as they left it — the version holding their changes
// restored — a value counted as changed afterwards, the restore being a
// later change, and a second revert kept it (2026-12-29).

// pageHistoryRevertSpan is a block or a field the reverted versions changed:
// before them, and as the last of them left it.
type pageHistoryRevertSpan[State any] struct {
	before, left State
	// open while the reverted versions were the last to change it, and moved
	// once someone else moved it since, which its state doesn't say.
	open, moved bool
}

// notePageHistoryRevertSpan keeps a version's change of a thing from now to
// after. Changed by someone else between the reverted versions, it goes back
// to what they made of it; taken back by them and brought back as it was, to
// what it was before all of the reverted ones. began runs where the state it
// goes back to is set, and answers it.
func notePageHistoryRevertSpan[State any](
	spans map[string]*pageHistoryRevertSpan[State], id string, reverted, moved bool, now, after State,
	same func(State, State) bool, began func() State,
) {
	span := spans[id]
	if !reverted {
		if span != nil {
			span.open, span.moved = false, span.moved || moved
		}
		return
	}
	if span == nil || !span.open && (span.moved || !same(span.left, now)) {
		span = &pageHistoryRevertSpan[State]{before: began()}
		spans[id] = span
	}
	span.open, span.left = true, after
}

// takes says whether a thing that reads now goes back, and whether it stays
// for having been changed since: neither once it reads as before already.
func (span *pageHistoryRevertSpan[State]) takes(now State, same func(State, State) bool) (back, kept bool) {
	switch {
	case span.open || !span.moved && same(span.left, now):
		return true, false
	case !span.moved && same(span.before, now):
		return false, false
	}
	return false, true
}

func samePageHistoryRevertBlockState(left, right pageHistoryRevertBlock) bool {
	return left.Present == right.Present && left.key == right.key
}

func samePageHistoryRevertField(left, right json.RawMessage) bool {
	return pageHistorySameJSON(string(left), string(right))
}
