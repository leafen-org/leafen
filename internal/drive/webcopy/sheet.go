package webcopy

import (
	"encoding/xml"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// sheetParts are the parts of a sheet that are copied, the rest left behind:
// comments, rules for what may be typed, scenarios, controls, protection, and
// what its writer's program added of its own.
var sheetParts = map[string]bool{
	"sheetPr": true, "dimension": true, "sheetViews": true, "sheetFormatPr": true, "cols": true, "sheetData": true, "autoFilter": true,
	"mergeCells": true, "phoneticPr": true, "conditionalFormatting": true, "hyperlinks": true, "printOptions": true, "pageMargins": true,
	"pageSetup": true, "headerFooter": true, "rowBreaks": true, "colBreaks": true, "drawing": true, "tableParts": true,
}

func (book *workbook) copySheet(one *sheet) error {
	hidden := &lines{}
	if one.kind == "worksheet" {
		read, err := book.linesOf(one)
		if err != nil {
			return err
		}
		hidden = read
		if err := book.work(one); err != nil {
			return err
		}
	}
	copying := &sheetCopy{book: book, sheet: one, hidden: hidden, comes: func(string) bool { return false }}
	return book.copy(one.part, part{
		rules: cutRules{start: copying.start, text: copying.text},
		told:  func(_ []relation, comes func(string) bool) { copying.comes = comes },
		follows: map[string]follow{
			"hyperlink": link,
			"drawing":   func(relation) (part, bool) { return book.drawing(one, hidden), true },
			"table":     func(of relation) (part, bool) { return book.table(of, hidden) },
		},
	})
}

// sheetCopy is one sheet as it is copied.
type sheetCopy struct {
	book        *workbook
	sheet       *sheet
	hidden      *lines
	comes       func(id string) bool
	row, column int
	merged      []area
	// shared says that the cell being copied names one of the workbook's
	// shared strings.
	shared bool
	// stays says that its formula does, the file having no value of it.
	stays bool
	// columnsTo is the last column a <col> kept says something of.
	columnsTo int
}

func (copying *sheetCopy) start(part *cut, found *element) verdict {
	switch depth := len(part.path); {
	case depth == 1:
		return keep
	case depth == 2 && !sheetParts[found.name]:
		return drop
	case found.name == "extLst":
		return drop
	}
	switch within := part.within(1); {
	case found.name == "cols":
		return await
	case found.name == "col" && within == "cols":
		return copying.col(part, found)
	case found.name == "row" && within == "sheetData":
		copying.row, copying.column = rowNumber(found, copying.row), 0
		copying.merged = copying.hidden.covering(copying.row)
	case found.name == "c" && within == "row":
		return copying.cell(found)
	case found.name == "f" && within == "c":
		if copying.stays {
			found.only()
			return keep
		}
		return drop
	case found.name == "sheetPr":
		found.without("codeName", "published", "syncRef")
	case found.name == "autoFilter", found.name == "dimension":
		// What a filter lets through is said in what it holds.
		return bare
	case found.name == "pageSetup":
		found.without("id")
	case found.name == "hyperlinks", found.name == "tableParts", found.name == "conditionalFormatting":
		found.without("count")
		return await
	case found.name == "hyperlink":
		return copying.hyperlink(part, found)
	case found.name == "cfRule":
		return copying.rule(found)
	case found.name == "cfvo":
		if _, err := strconv.ParseFloat(found.value("val"), 64); found.value("val") != "" && err != nil {
			part.letGo(true)
		}
	case found.name == "drawing", found.name == "tablePart":
		if !copying.comes(found.value("id")) {
			return drop
		}
		if found.name == "tablePart" {
			part.letGo(false)
		}
	}
	return keep
}

// col copies a <col> that says something of columns no <col> before it has:
// one that names none (its first past its last, or past a sheet's columns),
// one of columns said already, and one that says nothing but which they are
// are left behind. A sheet can hold millions of them, and a page's reader's
// browser would read each.
func (copying *sheetCopy) col(part *cut, found *element) verdict {
	from, errFrom := strconv.Atoi(found.value("min"))
	to, errTo := strconv.Atoi(found.value("max"))
	if errFrom != nil || errTo != nil || from < 1 || from > to || to > columnsMost || from <= copying.columnsTo {
		return drop
	}
	says := slices.ContainsFunc(found.attributes, func(attribute xml.Attr) bool {
		return attribute.Name.Space != "xmlns" && !slices.Contains([]string{"min", "max", "xmlns"}, attribute.Name.Local)
	})
	if !says {
		return drop
	}
	copying.columnsTo = to
	part.letGo(false)
	return keep
}

// cell copies a cell: its place and look, and its value where it is seen.
func (copying *sheetCopy) cell(found *element) verdict {
	row, column := cellPlace(found, copying.row, copying.column)
	copying.column, copying.shared = column, found.value("t") == "s"
	copying.stays = false
	if unworked := copying.hidden.unworked; unworked != nil {
		if _, blank := unworked.formulas[place{row, column}]; blank && copying.hidden.sees(row, column, copying.merged) {
			if copying.stays = unworked.stays[place{row, column}]; !copying.stays {
				copying.book.said.Blanks++
			}
		}
	}
	found.without("cm", "vm", "ph")
	look, _ := strconv.Atoi(found.value("s"))
	if !copying.hidden.sees(row, column, copying.merged) || copying.book.unseen[look] {
		found.without("t")
		return bare
	}
	return keep
}

func (copying *sheetCopy) text(part *cut, words string) string {
	switch {
	case copying.shared && part.within(0) == "v":
		if at, err := strconv.Atoi(strings.TrimSpace(words)); err == nil {
			copying.book.strings[at] = true
		}
	case part.within(0) == "formula" && part.within(1) == "cfRule":
		if _, err := strconv.ParseFloat(strings.TrimSpace(words), 64); err != nil {
			part.letGo(true)
		}
	}
	return words
}

// hyperlink copies a link of a cell that is seen, to an address or to a place
// in a sheet that stays.
func (copying *sheetCopy) hyperlink(part *cut, found *element) verdict {
	at, ok := areaAt(found.value("ref"))
	if !ok || !copying.hidden.shows(at) {
		return drop
	}
	if id := found.value("id"); id != "" && !copying.comes(id) {
		return drop
	}
	if place := found.value("location"); found.value("id") == "" && !copying.book.staysAt(place) {
		return drop
	}
	part.letGo(false)
	return keep
}

// rule copies a rule of how cells look by their values: those that say all
// they say by themselves or with a number. One worked out by a formula, or
// that looks for words, says what the page doesn't.
func (copying *sheetCopy) rule(found *element) verdict {
	switch found.value("type") {
	case "colorScale", "dataBar", "iconSet", "top10", "aboveAverage", "duplicateValues", "uniqueValues", "cellIs":
		return hold
	}
	return drop
}

var ownPlace = regexp.MustCompile(`^(?:'((?:[^']|'')+)'|([^'!,()\[\]]+))!\$?[A-Z]{1,3}\$?\d+(?::\$?[A-Z]{1,3}\$?\d+)?$`)

// staysAt says whether a reference is to cells of a sheet that stays.
func (book *workbook) staysAt(place string) bool {
	one, _, ok := book.placeOf(place)
	return ok && one.stays
}

// placeOf reads a reference to one block of a sheet's cells.
func (book *workbook) placeOf(reference string) (*sheet, area, bool) {
	found := ownPlace.FindStringSubmatch(strings.TrimSpace(reference))
	if found == nil {
		return nil, area{}, false
	}
	at, ok := areaAt(strings.ReplaceAll(reference[strings.LastIndex(reference, "!")+1:], "$", ""))
	for _, one := range book.sheets {
		if one.name == sheetNamed(found) {
			return one, at, ok
		}
	}
	return nil, area{}, false
}

// table copies how a table looks: its area, its columns and its style. One
// with a column, or its names, out of sight is left behind: it would name
// what isn't shown.
func (book *workbook) table(of relation, hidden *lines) (part, bool) {
	whole, ok := area{}, false
	err := book.scan(of.target, cutRules{start: func(part *cut, found *element) verdict {
		if found.name == "table" {
			whole, ok = areaAt(found.value("ref"))
		}
		return drop
	}})
	if err != nil || !ok || hidden.rows[whole.top] || hidden.anyColumn(whole.left, whole.right) {
		return part{}, false
	}
	return part{rules: cutRules{start: func(part *cut, found *element) verdict {
		switch found.name {
		case "table":
			found.only("id", "name", "displayName", "ref", "headerRowCount", "totalsRowCount", "totalsRowShown", "headerRowDxfId", "dataDxfId", "totalsRowDxfId",
				"headerRowBorderDxfId", "tableBorderDxfId", "totalsRowBorderDxfId")
		case "tableColumns", "tableStyleInfo":
		case "tableColumn":
			found.only("id", "name", "totalsRowLabel", "headerRowDxfId", "dataDxfId", "totalsRowDxfId")
			return bare
		case "autoFilter":
			return bare
		default:
			return drop
		}
		return keep
	}}}, true
}
