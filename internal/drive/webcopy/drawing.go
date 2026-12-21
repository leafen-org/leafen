package webcopy

import (
	"strconv"
	"strings"
)

// drawing copies what stands over a sheet's cells — pictures, shapes and
// charts — but what is hidden itself or stands in hidden rows or columns.
func (book *workbook) drawing(on *sheet, hidden *lines) part {
	var comes func(string) bool
	var from, to [2]int
	place := func(part *cut, words string) {
		at, err := strconv.Atoi(strings.TrimSpace(words))
		axis := map[string]int{"row": 0, "col": 1}
		if which, ok := axis[part.within(0)]; ok && err == nil {
			switch part.within(1) {
			case "from":
				from[which] = at + 1
			case "to":
				to[which] = at + 1
			}
		}
	}
	rules := cutRules{start: func(part *cut, found *element) verdict {
		switch found.name {
		case "twoCellAnchor", "oneCellAnchor", "absoluteAnchor":
			from, to = [2]int{}, [2]int{}
			return hold
		case "sp", "pic", "graphicFrame", "cxnSp", "grpSp":
			found.without("macro", "textlink")
			if part.within(1) == "grpSp" {
				return hold
			}
		case "chart":
			if found.value("id") != "" && !comes(found.value("id")) {
				part.letGo(true)
			}
		case "graphicData":
			if uri := found.value("uri"); !strings.HasSuffix(uri, "/chart") {
				part.letGo(true)
			}
		case "compatExt":
			part.letGo(true)
		}
		return dropHidden(part, found, func(id string) bool { return comes(id) })
	}, text: func(part *cut, words string) string {
		place(part, words)
		return words
	}, end: func(part *cut, name string) {
		if name != "twoCellAnchor" || from[0] == 0 || to[0] == 0 {
			return
		}
		if !hidden.shows(area{from[0], from[1], max(from[0], to[0]), max(from[1], to[1])}) {
			part.letGo(true)
		}
	}}
	return part{rules: rules, told: func(_ []relation, told func(string) bool) { comes = told }, follows: map[string]follow{
		"image": book.picture, "hyperlink": link, "chart": func(of relation) (part, bool) { return book.chart(of, book.chartCells) },
	}}
}

// dropHidden leaves out what a drawing of any kind hides, and links that lead
// nowhere in the copy.
func dropHidden(part *cut, found *element, comes func(id string) bool) verdict {
	switch found.name {
	case "cNvPr", "docPr":
		if found.on("hidden") {
			part.letGo(true)
		}
		// What a thing is called and told of it isn't drawn: a picture's is often where it was kept.
		found.without("descr", "title")
		found.set("name", "")
	case "hlinkClick", "hlinkHover", "hlinkMouseOver":
		action, _, _ := strings.Cut(found.value("action"), "?")
		if id := found.pointer("id"); id != "" && !comes(id) || !linkActions[action] {
			return drop
		}
		found.without("invalidUrl")
	case "custDataLst", "custData", "tags":
		return drop
	}
	return keep
}

// drawnExtensions are the additions of later programs that are drawn: a
// picture's sharper form, and where a film or a sound is.
var drawnExtensions = map[string]bool{"{96DAC541-7B7A-43D3-8B79-37D633B846F1}": true, "{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}": true}

// extension keeps, of what later programs added to a drawing, only what is
// drawn; is is false for an element that is no such addition.
func extension(part *cut, found *element) (said verdict, is bool) {
	switch {
	case found.name == "extLst":
		return await, true
	case found.name != "ext" || part.within(1) != "extLst":
		return keep, false
	case !drawnExtensions[strings.ToUpper(found.value("uri"))]:
		return drop, true
	}
	part.letGo(false)
	return keep, true
}

// linkActions are what a link in a drawing may do: open an address, go to
// another slide, or play what it is on.
var linkActions = map[string]bool{"": true, "ppaction://hlinkshowjump": true, "ppaction://hlinksldjump": true, "ppaction://media": true}

// chartCells says, for a chart's reference, whether it may be said in the
// copy, and which of the values it shows are of hidden cells.
type chartCells func(reference string) (said bool, hidden func(at int) bool)

func (book *workbook) chartCells(reference string) (bool, func(int) bool) {
	none := func(int) bool { return false }
	one, at, ok := book.placeOf(reference)
	if !ok {
		// More than one block, or a name: what it shows of hidden cells can't be told from the rest.
		for _, each := range book.sheets {
			if each.kind == "worksheet" && strings.Contains(reference, strings.ReplaceAll(each.name, "'", "''")) {
				if lines, err := book.linesOf(each); err != nil || lines.any() {
					return false, func(int) bool { return true }
				}
			}
		}
		return false, none
	}
	if one.kind != "worksheet" {
		return one.stays, none
	}
	lines, err := book.linesOf(one)
	if err != nil {
		return false, func(int) bool { return true }
	}
	if !lines.any() {
		return one.stays, none
	}
	wide := at.right - at.left + 1
	return one.stays, func(place int) bool {
		return lines.rows[at.top+place/wide] || lines.column(at.left+place%wide)
	}
}

// chart copies a chart with the values it draws, kept in the chart itself:
// the workbook an office file keeps behind one stays behind.
func (file *office) chart(of relation, cells chartCells) (part, bool) {
	rules, err := file.chartRules(of.target, cells)
	if err != nil {
		return part{}, false
	}
	return part{rules: rules, follows: map[string]follow{
		"image": file.picture, "hyperlink": link, "chartStyle": plain, "chartColorStyle": plain, "themeOverride": plain,
		"chartUserShapes": func(relation) (part, bool) {
			return part{rules: cutRules{start: func(part *cut, found *element) verdict {
				if strings.HasSuffix(found.name, "SizeAnchor") {
					return hold
				}
				found.without("macro", "textlink")
				return dropHidden(part, found, func(string) bool { return true })
			}}, follows: map[string]follow{"image": file.picture}}, true
		},
	}}, true
}

// chartRules are how a chart's part is copied, as cells say of what it shows.
func (file *office) chartRules(name string, cells chartCells) (cutRules, error) {
	// Whether a chart draws hidden cells is said after what it draws.
	drawsHidden := false
	err := file.scan(name, cutRules{start: func(_ *cut, found *element) verdict {
		if found.name == "plotVisOnly" {
			drawsHidden = found.value("val") == "0" || found.value("val") == "false"
		}
		return keep
	}})
	if err != nil {
		return cutRules{}, err
	}
	hidden := func(int) bool { return false }
	return cutRules{start: func(part *cut, found *element) verdict {
		switch found.name {
		case "extLst", "externalData", "pivotSource", "pivotFmts", "protection":
			return drop
		case "numRef", "strRef", "multiLvlStrRef":
			hidden = func(int) bool { return false }
		case "pt":
			if at, err := strconv.Atoi(found.value("idx")); err != nil || hidden(at) && !drawsHidden {
				return drop
			}
		}
		return dropHidden(part, found, func(string) bool { return true })
	}, text: func(part *cut, words string) string {
		if part.within(0) != "f" {
			return words
		}
		said := false
		if said, hidden = cells(words); said {
			return words
		}
		return "#REF!"
	}}, nil
}
