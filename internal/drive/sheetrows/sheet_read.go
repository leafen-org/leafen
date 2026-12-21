package sheetrows

import (
	"encoding/xml"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// scanned is what is read of a sheet: the names its first row gives, and,
// of one read to its end, its last row's number and where in it its
// dimension is said and a row goes.
type scanned struct {
	names []named
	last  int
	// dimensions are where its dimensions' tags begin and end.
	dimensions []span
	// Where its data ends: before its end tag, or its one tag that opens
	// and closes it, and the prefix its elements are written with.
	ends, closed bool
	end          span
	prefix       string
}

// named is a cell of a sheet's first row: its place and its words, or the
// index of the shared string it names (shared), and that string's words
// where the workbook has it (string, read).
type named struct {
	at, words    string
	shared, read bool
	string       string
}

// span is where something is in a part, from its byte to the one past it.
type span struct{ from, to int64 }

// dimensionsMost are the most dimension tags of a sheet given its new row,
// and tagLongest the longest one.
const (
	dimensionsMost = 16
	tagLongest     = 1 << 16
)

// errStop ends a walk once what it is for is read.
var errStop = errors.New("sheetrows: read")

// scan reads a sheet for the names its first row gives; whole, to its end.
func (book *workbook) scan(name string, whole bool) (*scanned, error) {
	found := &scanned{}
	opened, err := book.part(name)
	if err != nil {
		return nil, err
	}
	defer opened.Close()
	decoder := xml.NewDecoder(opened)
	row, at, kind := 0, "", ""
	var words strings.Builder
	in := false
	opening := span{-1, -1}
	for {
		before := decoder.InputOffset()
		token, err := decoder.RawToken()
		if book.over {
			return nil, ErrTooLarge
		}
		if err != nil {
			return found, nil
		}
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case "row":
				if number, err := strconv.Atoi(attr(token, "r")); err == nil {
					row = number
				} else {
					row++
				}
				found.last = max(found.last, row)
			case "c":
				at, kind = attr(token, "r"), attr(token, "t")
				words.Reset()
			case "v", "t":
				in = row == 1
			case "dimension":
				if after := decoder.InputOffset(); len(found.dimensions) < dimensionsMost && after-before <= tagLongest {
					found.dimensions = append(found.dimensions, span{before, after})
				}
			case "sheetData":
				opening, found.prefix = span{before, decoder.InputOffset()}, prefixOf(token.Name)
			}
		case xml.EndElement:
			switch token.Name.Local {
			case "v", "t":
				in = false
			case "c":
				if row == 1 {
					if err := found.add(book, at, kind, words.String()); err != nil {
						return nil, err
					}
				}
			case "row":
				if !whole && row == 1 {
					return found, nil
				}
			case "sheetData":
				if found.ends {
					break
				}
				// One tag that opens and closes it is ended with nothing read.
				found.ends, found.closed = true, decoder.InputOffset() == before && opening.to == before
				found.end, found.prefix = span{before, before}, prefixOf(token.Name)
				if found.closed {
					found.end = opening
				}
			}
		case xml.CharData:
			if in && words.Len() < nameLongest {
				words.Write(token[:min(len(token), nameLongest-words.Len())])
			}
		}
	}
}

// prefixOf is how an element's name is written before its own.
func prefixOf(name xml.Name) string {
	if name.Space == "" {
		return ""
	}
	return name.Space + ":"
}

// add keeps a name the first row gives a column.
func (found *scanned) add(book *workbook, at, kind, words string) error {
	words = strings.TrimSpace(words)
	if lettersOf(at) == "" || words == "" {
		return nil
	}
	if len(found.names) == columnsMost {
		return ErrTooLarge
	}
	if err := book.name(words); err != nil {
		return err
	}
	found.names = append(found.names, named{at: at, words: words, shared: kind == "s"})
	return nil
}

// sharedOf reads the shared strings the sheets' first rows name, and no
// further than the last of them.
func (book *workbook) sharedOf(sheets map[string]*scanned) error {
	wanted := map[int][]*named{}
	last := -1
	for _, found := range sheets {
		if found == nil {
			continue
		}
		for at := range found.names {
			one := &found.names[at]
			if index, err := strconv.Atoi(one.words); err == nil && one.shared && index >= 0 {
				wanted[index], last = append(wanted[index], one), max(last, index)
			}
		}
	}
	if last < 0 || book.parts["xl/sharedStrings.xml"] == nil {
		return nil
	}
	index, guide, in := -1, 0, false
	var words strings.Builder
	err := book.each("xl/sharedStrings.xml", false, func(token xml.Token) error {
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case "si":
				index++
				in = wanted[index] != nil
				words.Reset()
			case "rPh":
				guide++
			}
		case xml.EndElement:
			switch token.Name.Local {
			case "si":
				for _, one := range wanted[index] {
					one.string, one.read = strings.TrimSpace(words.String()), true
					if err := book.name(one.string); err != nil {
						return err
					}
				}
				if in = false; index >= last {
					return errStop
				}
			case "rPh":
				guide--
			}
		case xml.CharData:
			if in && guide == 0 && words.Len() < nameLongest {
				words.Write(token[:min(len(token), nameLongest-words.Len())])
			}
		}
		return nil
	})
	if errors.Is(err, errStop) || errors.Is(err, ErrNotWorkbook) {
		return nil
	}
	return err
}

// columns are the names the first row gives, in the order of their columns:
// of a cell that names a shared string the workbook has, its words.
func (found *scanned) columns() []Column {
	columns := []Column{}
	for _, one := range found.names {
		name := one.words
		if one.shared && one.read {
			name = one.string
		}
		if name != "" {
			columns = append(columns, Column{Ref: lettersOf(one.at), Name: name})
		}
	}
	slices.SortStableFunc(columns, func(a, b Column) int { return indexOf(a.Ref) - indexOf(b.Ref) })
	return columns
}

// lettersOf is a cell's column ("C" of "C12").
func lettersOf(ref string) string {
	end := strings.IndexFunc(ref, func(r rune) bool { return r < 'A' || r > 'Z' })
	if end < 0 {
		return ref
	}
	return ref[:end]
}

// indexOf is a column's place, A as 1.
func indexOf(letters string) int {
	index := 0
	for _, r := range letters {
		index = index*26 + int(r-'A') + 1
	}
	return index
}
