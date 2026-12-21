package webcopy

import (
	"slices"
	"strconv"
	"strings"
)

// lines are a sheet's rows and columns that aren't shown, and its cells
// merged into one.
type lines struct {
	rows    map[int]bool
	columns []span
	merges  []area
	// next and open are the merges still to come and those that reach the
	// row at, read from the top down (covering).
	next, at int
	open     []area
	// unworked are its cells with a formula and no value, and rowList its
	// hidden rows in their order.
	unworked *unworked
	rowList  []int
}

type span struct{ from, to int }

const (
	rowsMost    = 1 << 20
	columnsMost = 1 << 14
)

// linesOf reads a sheet for them, once.
func (book *workbook) linesOf(one *sheet) (*lines, error) {
	if one.lines != nil {
		return one.lines, nil
	}
	found := &lines{rows: map[int]bool{}, unworked: &unworked{formulas: map[place]string{}}}
	row, column := 0, 0
	var at place
	formula, said, valued := "", false, false
	err := book.scan(one.part, cutRules{start: func(part *cut, each *element) verdict {
		switch each.name {
		case "c":
			row, column = cellPlace(each, row, column)
			at, formula, said, valued = place{row, column}, "", false, each.value("t") == "str"
		case "f":
			// One of a block, or shared with other cells, isn't this cell's alone.
			said = true
			if each.value("t") != "" || each.value("ref") != "" {
				formula = "{"
			}
		case "is":
			return drop
		case "col":
			from, _ := strconv.Atoi(each.value("min"))
			to, _ := strconv.Atoi(each.value("max"))
			if each.on("hidden") || isNone(each.value("width")) {
				found.columns = append(found.columns, span{from, to})
			}
		case "row":
			row, column = rowNumber(each, row), 0
			if each.on("hidden") || isNone(each.value("ht")) {
				found.rows[row] = true
				found.rowList = append(found.rowList, row)
			}
		case "mergeCell":
			if merged, ok := areaAt(each.value("ref")); ok {
				found.merges = append(found.merges, merged)
			}
		}
		return keep
	}, text: func(part *cut, words string) string {
		switch part.within(0) {
		case "f":
			formula += words
		case "v":
			valued = valued || strings.TrimSpace(words) != ""
		}
		return words
	}, end: func(_ *cut, name string) {
		if name == "c" && said && !valued {
			found.unworked.formulas[at] = strings.TrimSpace(formula)
		}
	}})
	if err != nil {
		return nil, err
	}
	slices.Sort(found.rowList)
	found.rowList = slices.Compact(found.rowList)
	slices.SortFunc(found.merges, func(one, other area) int { return one.top - other.top })
	found.columns = joined(found.columns)
	one.lines = found
	return found, nil
}

// cellPlace is a cell's own place, or the one after the cell before it.
func cellPlace(found *element, row, before int) (int, int) {
	if said, column, ok := cellAt(found.value("r")); ok {
		return said, column
	}
	return row, before + 1
}

// wholly says whether every cell of an area is shown.
func (hidden *lines) wholly(of area) bool {
	at, _ := slices.BinarySearch(hidden.rowList, of.top)
	return (at == len(hidden.rowList) || hidden.rowList[at] > of.bottom) && !hidden.anyColumn(of.left, of.right)
}

// joined are a sheet's hidden columns as spans in their order, each apart
// from the next, so that a column is looked for in them, however many
// <col> a sheet has, by halves: those that say no column are left out.
func joined(spans []span) []span {
	spans = slices.DeleteFunc(spans, func(one span) bool { return one.from > one.to })
	slices.SortFunc(spans, func(one, other span) int { return one.from - other.from })
	kept := spans[:0]
	for _, one := range spans {
		if last := len(kept) - 1; last >= 0 && one.from <= kept[last].to+1 {
			kept[last].to = max(kept[last].to, one.to)
			continue
		}
		kept = append(kept, one)
	}
	return kept
}

// spanFrom is the first hidden span that reaches column at or past it.
func (hidden *lines) spanFrom(at int) int {
	found, _ := slices.BinarySearchFunc(hidden.columns, at, func(one span, at int) int { return one.to - at })
	return found
}

// anyColumn says whether any column from left to right is hidden.
func (hidden *lines) anyColumn(left, right int) bool {
	found := hidden.spanFrom(left)
	return found < len(hidden.columns) && hidden.columns[found].from <= right
}

// work settles which formulas of a sheet's cells without a value stay.
func (book *workbook) work(one *sheet) error {
	cells := one.lines.unworked
	if len(cells.formulas) == 0 {
		return nil
	}
	// What cells in view hold and the copy leaves out: behind a merged cell,
	// or in a format that shows nothing.
	emptied := []place{}
	row, column, seen := 0, 0, true
	err := book.scan(one.part, cutRules{start: func(part *cut, each *element) verdict {
		switch each.name {
		case "row":
			row, column = rowNumber(each, row), 0
		case "c":
			row, column = cellPlace(each, row, column)
			look, _ := strconv.Atoi(each.value("s"))
			seen = !book.unseen[look] && one.lines.sees(row, column, one.lines.covering(row))
		case "v", "is", "f":
			if !seen {
				emptied, seen = append(emptied, place{row, column}), true
			}
		}
		return keep
	}})
	if err != nil {
		return err
	}
	// A cell out of view is no one's to show.
	for at := range cells.formulas {
		if !one.lines.wholly(area{at.row, at.column, at.row, at.column}) {
			delete(cells.formulas, at)
		}
	}
	cells.settle(one.lines, emptied)
	return nil
}

// isNone says whether a width or a height is none at all.
func isNone(size string) bool {
	said, err := strconv.ParseFloat(size, 64)
	return err == nil && said <= 0
}

// rowNumber is a row's own number, or the one after the row before it.
func rowNumber(found *element, before int) int {
	if said, err := strconv.Atoi(found.value("r")); err == nil && said > 0 {
		return said
	}
	return before + 1
}

func (hidden *lines) column(at int) bool { return hidden.anyColumn(at, at) }

func (hidden *lines) any() bool { return len(hidden.rows) > 0 || len(hidden.columns) > 0 }

// shows says whether any cell of an area is shown.
func (hidden *lines) shows(of area) bool {
	// Fewer rows of it hidden than it has, counted by halves.
	first, _ := slices.BinarySearch(hidden.rowList, of.top)
	past, _ := slices.BinarySearch(hidden.rowList, of.bottom+1)
	rows := past-first < of.bottom-of.top+1
	// The first column not hidden past the left one, by the span that hides it.
	shown, right := of.left, min(of.right, columnsMost)
	if found := hidden.spanFrom(shown); found < len(hidden.columns) && hidden.columns[found].from <= shown {
		shown = hidden.columns[found].to + 1
	}
	return rows && shown <= right
}

// covering are the merges that reach a row; rows are asked for from the top
// down, as a sheet has them, and from the top again where it hasn't.
func (hidden *lines) covering(row int) []area {
	if row < hidden.at {
		hidden.next, hidden.open = 0, nil
	}
	hidden.at = row
	for hidden.next < len(hidden.merges) && hidden.merges[hidden.next].top <= row {
		hidden.open = append(hidden.open, hidden.merges[hidden.next])
		hidden.next++
	}
	hidden.open = slices.DeleteFunc(hidden.open, func(one area) bool { return one.bottom < row })
	return hidden.open
}

// says whether what a cell holds is seen: not in a hidden row or column, and
// not behind a merged cell, which shows the first of its cells alone, and
// shows it while any part of it is in view.
func (hidden *lines) sees(row, column int, merged []area) bool {
	for _, one := range merged {
		if one.top <= row && row <= one.bottom && one.left <= column && column <= one.right {
			return one.top == row && one.left == column && hidden.shows(one)
		}
	}
	return !hidden.rows[row] && !hidden.column(column)
}
