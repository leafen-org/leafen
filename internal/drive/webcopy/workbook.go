package webcopy

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// workbook copies a spreadsheet: the sheets asked for that it shows, the
// values of their cells in the place of what worked them out, and the
// strings, styles and drawings those use. A hidden row or column stays as
// one, with nothing in it.
type workbook struct {
	*office
	sheets []*sheet
	// strings are the places, among the workbook's shared strings, of those
	// a cell that stays says.
	strings map[int]bool
	// unseen are the places of the cell formats that show nothing of a value.
	unseen map[int]bool
}

// sheet is one of the workbook's, read for what of it isn't shown.
type sheet struct {
	name, id, kind, part string
	stays                bool
	lines                *lines
}

const (
	sheetSpace      = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	relationSpace   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	strictSheets    = "http://purl.oclc.org/ooxml/spreadsheetml/main"
	strictRelations = "http://purl.oclc.org/ooxml/officeDocument/relationships"
)

func (file *office) workbook(asked []string) error {
	book := &workbook{office: file, strings: map[int]bool{}, unseen: map[int]bool{}}
	relations, err := file.relations(file.main)
	if err != nil {
		return err
	}
	parts := map[string]relation{}
	for _, each := range relations {
		parts[each.id] = each
	}
	var active int
	var dates, strict bool
	var names []printName
	var naming *printName
	err = file.scan(file.main, cutRules{start: func(part *cut, found *element) verdict {
		switch found.name {
		case "workbook":
			for _, attribute := range found.attributes {
				strict = strict || attribute.Value == strictSheets
			}
		case "workbookPr":
			dates = found.on("date1904")
		case "workbookView":
			if part.within(1) == "bookViews" && active == 0 {
				active, _ = strconv.Atoi(found.value("activeTab"))
			}
		case "sheet":
			one := &sheet{name: found.value("name")}
			// Its relationship's ID has a prefix, and its number none (sheetId).
			to := parts[found.value("id")]
			one.id, one.kind, one.part = to.id, to.kind, to.target
			state := found.value("state")
			one.stays = (state == "" || state == "visible") && (len(asked) == 0 || slices.Contains(asked, one.name)) &&
				(one.kind == "worksheet" || one.kind == "chartsheet") && file.parts[one.part] != nil
			book.sheets = append(book.sheets, one)
		case "definedName":
			naming = nil
			if at, err := strconv.Atoi(found.value("localSheetId")); err == nil && at >= 0 && at < len(book.sheets) && printNames[found.value("name")] {
				names = append(names, printName{name: found.value("name"), of: book.sheets[at]})
				naming = &names[len(names)-1]
			}
		}
		return keep
	}, text: func(part *cut, words string) string {
		if naming != nil && part.within(0) == "definedName" {
			naming.refers += words
		}
		return words
	}})
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(book.sheets, func(one *sheet) bool { return one.stays }) {
		return ErrNothing
	}
	for _, each := range relations {
		if each.kind == "styles" && file.parts[each.target] != nil {
			if err := book.readFormats(each.target); err != nil {
				return err
			}
		}
	}
	// The workbook's own part is written anew, with nothing of it that isn't here.
	stay := []relation{}
	written := strings.Builder{}
	space, of := sheetSpace, relationSpace
	if strict {
		space, of = strictSheets, strictRelations
	}
	written.WriteString(declaration + `<workbook xmlns="` + space + `" xmlns:r="` + of + `">`)
	if dates {
		written.WriteString(`<workbookPr date1904="1"/>`)
	}
	open, places := 0, map[*sheet]int{}
	for at, one := range book.sheets {
		if one.stays {
			if at == active {
				open = len(places)
			}
			places[one] = len(places)
		}
	}
	written.WriteString(`<bookViews><workbookView activeTab="` + strconv.Itoa(open) + `"/></bookViews><sheets>`)
	for _, one := range book.sheets {
		if one.stays {
			stay = append(stay, parts[one.id])
			written.WriteString(`<sheet name="` + escaped(one.name) + `" sheetId="` + strconv.Itoa(places[one]+1) + `" r:id="` + escaped(one.id) + `"/>`)
		}
	}
	written.WriteString(`</sheets>`)
	if names = slices.DeleteFunc(names, func(name printName) bool { return !name.of.stays || !name.ownSheetAlone() }); len(names) > 0 {
		written.WriteString(`<definedNames>`)
		for _, name := range names {
			written.WriteString(`<definedName name="` + name.name + `" localSheetId="` + strconv.Itoa(places[name.of]) + `">` + escaped(name.refers) + `</definedName>`)
		}
		written.WriteString(`</definedNames>`)
	}
	written.WriteString(`</workbook>`)
	into, err := file.create(file.main, file.typeOf(file.main))
	if err == nil {
		_, err = io.WriteString(into, written.String())
	}
	if err != nil {
		return err
	}
	// The strings are written once every cell has been seen.
	shared := ""
	for _, each := range relations {
		switch {
		case each.outside || file.parts[each.target] == nil:
		case each.kind == "styles":
			styles, _ := plain(each)
			if err := file.copy(each.target, styles); err != nil {
				return err
			}
			stay = append(stay, each)
		case each.kind == "theme":
			theme, _ := plain(each)
			theme.follows = map[string]follow{"image": file.picture}
			if err := file.copy(each.target, theme); err != nil {
				return err
			}
			stay = append(stay, each)
		case each.kind == "sharedStrings" && shared == "":
			shared = each.target
			stay = append(stay, each)
		}
	}
	for _, one := range book.sheets {
		if !one.stays {
			continue
		}
		if err := book.copySheet(one); err != nil {
			return err
		}
	}
	if shared != "" {
		if err := file.copy(shared, part{rules: book.stringRules()}); err != nil {
			return err
		}
	}
	return file.writeRelations(file.main, stay)
}

// printNames are the names kept, which say how a sheet prints.
var printNames = map[string]bool{"_xlnm.Print_Area": true, "_xlnm.Print_Titles": true}

type printName struct {
	name, refers string
	of           *sheet
}

var areaOfSheet = regexp.MustCompile(`^(?:'((?:[^']|'')+)'|([^'!,()\[\]]+))!\$?[A-Z]{0,3}\$?\d*(?::\$?[A-Z]{0,3}\$?\d*)?$`)

// ownSheetAlone says whether a name refers to areas of its own sheet and to
// nothing else.
func (name printName) ownSheetAlone() bool {
	for each := range strings.SplitSeq(name.refers, ",") {
		if found := areaOfSheet.FindStringSubmatch(strings.TrimSpace(each)); found == nil || sheetNamed(found) != name.of.name {
			return false
		}
	}
	return true
}

func sheetNamed(found []string) string {
	if found[1] != "" {
		return strings.ReplaceAll(found[1], "''", "'")
	}
	return found[2]
}

// readFormats finds the cell formats that show nothing of a number or of
// words (";;;"): what such a cell holds isn't on the page.
func (book *workbook) readFormats(styles string) error {
	blank, at := map[string]bool{}, 0
	return book.scan(styles, cutRules{start: func(part *cut, found *element) verdict {
		switch {
		case found.name == "numFmt" && part.within(1) == "numFmts":
			if code := strings.TrimSpace(found.value("formatCode")); len(code) >= 3 && strings.Trim(code, "; ") == "" {
				blank[found.value("numFmtId")] = true
			}
		case found.name == "xf" && part.within(1) == "cellXfs":
			if blank[found.value("numFmtId")] {
				book.unseen[at] = true
			}
			at++
		}
		return keep
	}})
}

// stringRules keep the strings the copy's cells say, each in its place,
// and leave the places of the others empty.
func (book *workbook) stringRules() cutRules {
	at := -1
	return cutRules{start: func(part *cut, found *element) verdict {
		switch {
		case found.name == "si" && part.within(1) == "sst":
			if at++; !book.strings[at] {
				return bare
			}
		case found.name == "extLst":
			return drop
		}
		return keep
	}}
}

// cellAt reads a cell's name, A1, as its row and column from 1.
func cellAt(name string) (row, column int, ok bool) {
	name = strings.ReplaceAll(name, "$", "")
	at := 0
	for at < len(name) && name[at] >= 'A' && name[at] <= 'Z' && at < 4 {
		column = column*26 + int(name[at]-'A') + 1
		at++
	}
	row, err := strconv.Atoi(name[at:])
	return row, column, err == nil && column > 0 && row > 0
}

// area is a block of cells, its first and last rows and columns from 1.
type area struct{ top, left, bottom, right int }

func areaAt(reference string) (area, bool) {
	from, to, ranged := strings.Cut(strings.TrimSpace(reference), ":")
	if !ranged {
		to = from
	}
	top, left, ok := cellAt(from)
	bottom, right, also := cellAt(to)
	if !ok || !also {
		return area{}, false
	}
	return area{min(top, bottom), min(left, right), max(top, bottom), max(left, right)}, true
}

func (held area) String() string {
	return fmt.Sprintf("R%dC%d:R%dC%d", held.top, held.left, held.bottom, held.right)
}
